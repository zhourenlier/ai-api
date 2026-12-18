package product

import (
	"container/list"
	"context"
	stdsql "database/sql"
	"errors"
	"fmt"
	"strconv"
	"sync"
	"time"

	"entgo.io/ent/dialect"
	entsql "entgo.io/ent/dialect/sql"
	_ "github.com/jackc/pgx/v5/stdlib"
	"golang.org/x/sync/singleflight"
	"project.com/conf"
	"project.com/data/product/ent"
	sharedmodel "project.com/model"
	"project.com/pkg/observability"
	"project.com/pkg/redisx"
	rediskeys "project.com/pkg/redisx/keys"
)

var (
	// ErrProductNotFound 表示按产品 ID 查询主库元数据不存在。
	ErrProductNotFound = errors.New("product not found")
	// ErrProductNotReady 表示产品当前未处于 ready 状态，禁止访问产品子库。
	ErrProductNotReady = errors.New("product not ready")
	// ErrProductDBUnavailable 表示产品子库连接失败或目标库不可达。
	ErrProductDBUnavailable = errors.New("product database unavailable")
	// ErrManagerClosed 表示连接池管理器已关闭。
	ErrManagerClosed = errors.New("product db manager closed")
)

// ProductMeta 描述连接池管理器所需的最小产品元数据，解耦主库具体实现。
type ProductMeta struct {
	ID         int
	ProductKey string
	DBName     string
	Status     int
}

// ProductMetaLookup 定义按产品 ID 获取主库产品元数据的窄接口。
type ProductMetaLookup interface {
	LookupProductByID(ctx context.Context, productID int) (ProductMeta, error)
}

// Opener 定义按 DSN 与连接池参数打开单产品子库连接的工厂函数，便于单元测试替换。
type Opener func(ctx context.Context, productID int, dsn string, cfg conf.ProductDBConfig) (*ProductData, error)

type cachedMeta struct {
	meta      ProductMeta
	expiresAt time.Time
}

type poolEntry struct {
	productID int
	data      *ProductData
	source    string
	element   *list.Element
}

// defaultEvictGrace 是连接池从 LRU 淘汰或主动驱逐后延迟关闭的默认宽限期，避免切断在途请求或事务。
const defaultEvictGrace = 30 * time.Second

// ProductDBManager 按整数 productId 懒加载、缓存并复用所有产品子库的连接池，并负责 LRU 延迟淘汰与关闭。
type ProductDBManager struct {
	cfg          conf.ProductData
	lookup       ProductMetaLookup
	opener       Opener
	redisCache   *redisx.Cache
	metrics      *observability.Metrics
	metaTTL      time.Duration
	evictGrace   time.Duration
	mu           sync.Mutex
	closed       bool
	pools        map[int]*poolEntry
	lru          *list.List
	metas        map[int]cachedMeta
	pendingClose map[*ProductData]*time.Timer
	sfGroup      singleflight.Group
}

// SetCache 注入 Redis 共享缓存以跨实例缓存产品元数据（TTL 60s），驱逐时同步删除 Redis Key。
func (m *ProductDBManager) SetCache(cache *redisx.Cache) *ProductDBManager {
	m.redisCache = cache
	return m
}

// SetEvictGrace 设置连接池淘汰或驱逐后的延迟关闭宽限期；非正值表示立即关闭，供测试或特殊场景调整。
func (m *ProductDBManager) SetEvictGrace(grace time.Duration) *ProductDBManager {
	m.mu.Lock()
	m.evictGrace = grace
	m.mu.Unlock()
	return m
}

// SetMetaTTL 设置未启用 Redis 时本地元数据缓存的有效期，供测试快速验证状态变更感知。
func (m *ProductDBManager) SetMetaTTL(ttl time.Duration) *ProductDBManager {
	m.mu.Lock()
	m.metaTTL = ttl
	m.mu.Unlock()
	return m
}

// NewProductDBManager 创建默认基于 PostgreSQL 驱动的多产品连接池管理器。
func NewProductDBManager(cfg conf.ProductData, lookup ProductMetaLookup, metrics *observability.Metrics) *ProductDBManager {
	return NewProductDBManagerWithOpener(cfg, lookup, defaultPostgresOpener, metrics)
}

// NewProductDBManagerWithOpener 创建支持自定义连接打开器的多产品连接池管理器，供测试注入假连接使用。
func NewProductDBManagerWithOpener(cfg conf.ProductData, lookup ProductMetaLookup, opener Opener, metrics *observability.Metrics) *ProductDBManager {
	if cfg.MaxCachedPools <= 0 {
		cfg.MaxCachedPools = 50
	}
	if opener == nil {
		opener = defaultPostgresOpener
	}
	return &ProductDBManager{
		cfg:          cfg,
		lookup:       lookup,
		opener:       opener,
		metrics:      metrics,
		metaTTL:      30 * time.Second,
		evictGrace:   defaultEvictGrace,
		pools:        make(map[int]*poolEntry),
		lru:          list.New(),
		metas:        make(map[int]cachedMeta),
		pendingClose: make(map[*ProductData]*time.Timer),
	}
}

// Get 按整数 productID 获取复用的产品子库连接池；命中缓存时同步校验产品元数据状态，首次访问经 singleflight 懒加载，超上限时按 LRU 延迟淘汰。
func (m *ProductDBManager) Get(ctx context.Context, productID int) (*ProductData, error) {
	if productID <= 0 {
		return nil, ErrProductNotFound
	}
	m.mu.Lock()
	if m.closed {
		m.mu.Unlock()
		return nil, ErrManagerClosed
	}
	entry, ok := m.pools[productID]
	var data *ProductData
	if ok {
		data = entry.data
	}
	m.mu.Unlock()

	if ok {
		if err := m.verifyCachedProduct(ctx, productID); err != nil {
			return nil, err
		}
		m.touchPool(productID)
		return data, nil
	}

	key := strconv.Itoa(productID)
	val, err, _ := m.sfGroup.Do(key, func() (any, error) {
		return m.openAndCache(ctx, productID)
	})
	if err != nil {
		return nil, err
	}
	return val.(*ProductData), nil
}

// verifyCachedProduct 校验已缓存连接池对应的产品是否仍存在且处于 ready 状态；若已停用或删除则主动移除并延迟关闭连接池。
func (m *ProductDBManager) verifyCachedProduct(ctx context.Context, productID int) error {
	meta, err := m.getMeta(ctx, productID)
	if err != nil {
		if errors.Is(err, ErrProductNotFound) {
			m.evictLocal(productID)
		}
		return err
	}
	if meta.Status != sharedmodel.ProductStatusReady {
		m.evictLocal(productID)
		return ErrProductNotReady
	}
	return nil
}

// touchPool 将仍处于活跃缓存中的连接池移至 LRU 队头。
func (m *ProductDBManager) touchPool(productID int) {
	m.mu.Lock()
	if !m.closed {
		if entry, ok := m.pools[productID]; ok {
			m.lru.MoveToFront(entry.element)
		}
	}
	m.mu.Unlock()
}

// openAndCache 读取产品元数据、解析公共或 overrides 配置、打开连接池并写入 LRU 缓存。
func (m *ProductDBManager) openAndCache(ctx context.Context, productID int) (*ProductData, error) {
	m.mu.Lock()
	if m.closed {
		m.mu.Unlock()
		return nil, ErrManagerClosed
	}
	if entry, ok := m.pools[productID]; ok {
		m.lru.MoveToFront(entry.element)
		data := entry.data
		m.mu.Unlock()
		return data, nil
	}
	m.mu.Unlock()

	meta, err := m.getMeta(ctx, productID)
	if err != nil {
		return nil, err
	}
	if meta.Status != sharedmodel.ProductStatusReady {
		return nil, ErrProductNotReady
	}
	dbCfg, source := m.cfg.ResolveProductDB(meta.ProductKey)
	dsn, err := dbCfg.BuildProductDSN(meta.DBName)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrProductDBUnavailable, err)
	}
	data, err := m.opener(ctx, productID, dsn, dbCfg)
	if err != nil {
		return nil, fmt.Errorf("%w: %s: %v", ErrProductDBUnavailable, conf.SanitizeDSN(dsn), err)
	}

	var evicted []*ProductData
	m.mu.Lock()
	if m.closed {
		m.mu.Unlock()
		_ = data.Close()
		return nil, ErrManagerClosed
	}
	if existing, ok := m.pools[productID]; ok {
		m.lru.MoveToFront(existing.element)
		m.mu.Unlock()
		_ = data.Close()
		return existing.data, nil
	}
	elem := m.lru.PushFront(productID)
	m.pools[productID] = &poolEntry{productID: productID, data: data, source: source, element: elem}
	for m.lru.Len() > m.cfg.MaxCachedPools {
		tail := m.lru.Back()
		if tail == nil {
			break
		}
		evictID := tail.Value.(int)
		m.lru.Remove(tail)
		if victim, ok := m.pools[evictID]; ok {
			delete(m.pools, evictID)
			evicted = append(evicted, victim.data)
			m.metrics.Increment(observability.ProductDBPoolEvictions)
		}
	}
	m.mu.Unlock()

	for _, victim := range evicted {
		m.scheduleClose(victim)
	}
	return data, nil
}

// getMeta 优先经 Redis 共享缓存读取产品元数据；未配置 Redis 时回退本地 30 秒内存缓存。
func (m *ProductDBManager) getMeta(ctx context.Context, productID int) (ProductMeta, error) {
	if m.lookup == nil {
		return ProductMeta{}, ErrProductNotFound
	}
	if m.redisCache != nil {
		meta, found, err := redisx.GetOrLoad(ctx, m.redisCache, rediskeys.ProductByID(productID), redisx.CacheOptions{
			TTL:     60 * time.Second,
			NullTTL: 10 * time.Second,
		}, func(loadCtx context.Context) (ProductMeta, bool, error) {
			loaded, lookupErr := m.lookup.LookupProductByID(loadCtx, productID)
			if errors.Is(lookupErr, ErrProductNotFound) {
				return ProductMeta{}, false, nil
			}
			if lookupErr != nil {
				return ProductMeta{}, false, lookupErr
			}
			return loaded, true, nil
		})
		if err != nil {
			return ProductMeta{}, err
		}
		if !found {
			return ProductMeta{}, ErrProductNotFound
		}
		return meta, nil
	}
	now := time.Now()
	m.mu.Lock()
	if cached, ok := m.metas[productID]; ok && now.Before(cached.expiresAt) {
		m.mu.Unlock()
		return cached.meta, nil
	}
	m.mu.Unlock()

	meta, err := m.lookup.LookupProductByID(ctx, productID)
	if err != nil {
		return ProductMeta{}, err
	}
	m.mu.Lock()
	m.metas[productID] = cachedMeta{meta: meta, expiresAt: now.Add(m.metaTTL)}
	m.mu.Unlock()
	return meta, nil
}

// Evict 主动移除并延迟关闭指定产品的连接池，同时清除本地与 Redis 元数据缓存，在产品停用时跨实例生效。
func (m *ProductDBManager) Evict(productID int) {
	m.evictLocal(productID)
	if m.redisCache != nil {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		_ = m.redisCache.Delete(ctx, rediskeys.ProductByID(productID))
	}
}

// evictLocal 仅移除当前进程内指定产品的连接池与本地元数据缓存，并按宽限期延迟关闭旧连接池。
func (m *ProductDBManager) evictLocal(productID int) {
	m.mu.Lock()
	delete(m.metas, productID)
	entry, ok := m.pools[productID]
	if ok {
		delete(m.pools, productID)
		m.lru.Remove(entry.element)
	}
	m.mu.Unlock()
	if ok && entry.data != nil {
		m.scheduleClose(entry.data)
	}
}

// scheduleClose 在宽限期结束后关闭被淘汰或驱逐的连接池，保护正在执行的短请求或事务不被中途切断。
func (m *ProductDBManager) scheduleClose(data *ProductData) {
	if data == nil {
		return
	}
	m.mu.Lock()
	if m.closed || m.evictGrace <= 0 {
		m.mu.Unlock()
		_ = data.Close()
		return
	}
	grace := m.evictGrace
	var timer *time.Timer
	timer = time.AfterFunc(grace, func() {
		m.mu.Lock()
		current, exists := m.pendingClose[data]
		if exists && current == timer {
			delete(m.pendingClose, data)
		}
		m.mu.Unlock()
		if exists && current == timer {
			_ = data.Close()
		}
	})
	m.pendingClose[data] = timer
	m.mu.Unlock()
}

// CachedCount 返回当前内存中缓存的产品连接池数量，供监控与测试断言使用。
func (m *ProductDBManager) CachedCount() int {
	m.mu.Lock()
	defer m.mu.Unlock()
	return len(m.pools)
}

// PendingCloseCount 返回当前处于延迟关闭宽限期内的连接池数量，供监控与测试断言使用。
func (m *ProductDBManager) PendingCloseCount() int {
	m.mu.Lock()
	defer m.mu.Unlock()
	return len(m.pendingClose)
}

// Close 立即关闭全部活跃与待延迟关闭的产品连接池并阻止后续新建连接，由进程退出清理链调用。
func (m *ProductDBManager) Close() error {
	m.mu.Lock()
	if m.closed {
		m.mu.Unlock()
		return nil
	}
	m.closed = true
	toClose := make([]*ProductData, 0, len(m.pools)+len(m.pendingClose))
	for _, entry := range m.pools {
		toClose = append(toClose, entry.data)
	}
	for data, timer := range m.pendingClose {
		timer.Stop()
		toClose = append(toClose, data)
	}
	m.pools = make(map[int]*poolEntry)
	m.metas = make(map[int]cachedMeta)
	m.pendingClose = make(map[*ProductData]*time.Timer)
	m.lru.Init()
	m.mu.Unlock()

	var firstErr error
	for _, item := range toClose {
		if err := item.Close(); err != nil && firstErr == nil {
			firstErr = err
		}
	}
	return firstErr
}

// defaultPostgresOpener 按配置连接池参数打开真实 PostgreSQL 连接池并校验连通性。
func defaultPostgresOpener(ctx context.Context, productID int, dsn string, cfg conf.ProductDBConfig) (*ProductData, error) {
	db, err := stdsql.Open("pgx", dsn)
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(cfg.MaxOpenConns)
	db.SetMaxIdleConns(cfg.MaxIdleConns)
	db.SetConnMaxIdleTime(cfg.ConnMaxIdleTime)
	db.SetConnMaxLifetime(cfg.ConnMaxLifetime)
	pingCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	if err := db.PingContext(pingCtx); err != nil {
		_ = db.Close()
		return nil, err
	}
	driver := entsql.OpenDB(dialect.Postgres, db)
	client := ent.NewClient(ent.Driver(driver))
	return NewProductData(productID, client, db), nil
}
