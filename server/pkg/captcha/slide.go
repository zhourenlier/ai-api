// Package captcha 基于开源 go-captcha v2 提供滑动拼图验证码生成与坐标容差核验封装。
package captcha

import (
	"fmt"
	"sync"

	"github.com/google/wire"
	"github.com/wenlng/go-captcha-assets/resources/imagesv2"
	"github.com/wenlng/go-captcha-assets/resources/tiles"
	"github.com/wenlng/go-captcha/v2/base/option"
	"github.com/wenlng/go-captcha/v2/slide"
)

const (
	defaultMasterWidth  = 300
	defaultMasterHeight = 220
)

// SlideChallenge 描述单次生成的滑动拼图底图、滑块图、初始展示坐标及服务端私有目标坐标。
type SlideChallenge struct {
	ImageBase64  string
	ThumbBase64  string
	TargetX      int
	TargetY      int
	TileX        int
	TileY        int
	TileWidth    int
	TileHeight   int
	MasterWidth  int
	MasterHeight int
}

// SlideGenerator 封装 go-captcha v2 滑动拼图引擎，提供并发安全的拼图生成与坐标容差比对。
type SlideGenerator struct {
	mu      sync.Mutex
	captcha slide.Captcha
}

// NewSlideGenerator 加载内置底图与拼图轮廓素材并构建滑动拼图生成器。
func NewSlideGenerator() (*SlideGenerator, error) {
	bgImages, err := imagesv2.GetImages()
	if err != nil {
		return nil, fmt.Errorf("load captcha background images: %w", err)
	}
	rawTiles, err := tiles.GetTiles()
	if err != nil {
		return nil, fmt.Errorf("load captcha tile images: %w", err)
	}
	graphImages := make([]*slide.GraphImage, 0, len(rawTiles))
	for _, item := range rawTiles {
		graphImages = append(graphImages, &slide.GraphImage{
			OverlayImage: item.OverlayImage,
			ShadowImage:  item.ShadowImage,
			MaskImage:    item.MaskImage,
		})
	}
	builder := slide.NewBuilder(
		slide.WithImageSize(option.Size{Width: defaultMasterWidth, Height: defaultMasterHeight}),
		slide.WithGenGraphNumber(2),
		slide.WithEnableGraphVerticalRandom(true),
	)
	builder.SetResources(
		slide.WithGraphImages(graphImages),
		slide.WithBackgrounds(bgImages),
	)
	return &SlideGenerator{captcha: builder.Make()}, nil
}

// Generate 生成一次新的滑动拼图挑战数据，返回 Base64 底图、滑块图及用于 Redis 存储的目标坐标。
func (g *SlideGenerator) Generate() (SlideChallenge, error) {
	if g == nil || g.captcha == nil {
		return SlideChallenge{}, fmt.Errorf("slide captcha generator is not initialized")
	}
	g.mu.Lock()
	data, err := g.captcha.Generate()
	g.mu.Unlock()
	if err != nil {
		return SlideChallenge{}, fmt.Errorf("generate slide captcha: %w", err)
	}
	block := data.GetData()
	if block == nil {
		return SlideChallenge{}, fmt.Errorf("slide captcha block data missing")
	}
	masterBase64, err := data.GetMasterImage().ToBase64()
	if err != nil {
		return SlideChallenge{}, fmt.Errorf("encode master image: %w", err)
	}
	thumbBase64, err := data.GetTileImage().ToBase64()
	if err != nil {
		return SlideChallenge{}, fmt.Errorf("encode tile image: %w", err)
	}
	return SlideChallenge{
		ImageBase64:  masterBase64,
		ThumbBase64:  thumbBase64,
		TargetX:      block.X,
		TargetY:      block.Y,
		TileX:        block.DX,
		TileY:        block.DY,
		TileWidth:    block.Width,
		TileHeight:   block.Height,
		MasterWidth:  defaultMasterWidth,
		MasterHeight: defaultMasterHeight,
	}, nil
}

// CheckPoint 校验客户端提交的拼图落点坐标是否在允许像素容差范围内。
func (g *SlideGenerator) CheckPoint(x, y, targetX, targetY, tolerance int) bool {
	if tolerance <= 0 {
		tolerance = 5
	}
	return slide.Validate(x, y, targetX, targetY, tolerance)
}

// ProviderSet 聚合滑动拼图生成器供 Wire 依赖注入使用。
var ProviderSet = wire.NewSet(NewSlideGenerator)
