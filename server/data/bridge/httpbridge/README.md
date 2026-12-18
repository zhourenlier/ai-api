# HTTP 服务主库桥接层（`data/bridge/httpbridge`）

本目录为 `admin` 与 `api` 两个 HTTP 服务提供主库元数据与单产品维护状态的统一适配器，对接 `services/common` 中间件所需的窄接口。

## 暴露能力

- `MasterLookupAdapter`：同时实现 `common.ProductLookup`、`common.MaintenanceLookup` 与 `data/product.ProductMetaLookup`。
- `ProviderSet`：聚合 `NewMasterLookupAdapter` 供 Wire 依赖注入使用。

## 依赖边界与禁止事项

- 仅允许 HTTP 服务（`services/admin`、`services/api`）依赖；严禁 `services/worker` 导入本包。
- 不得直接导入 `data/default/ent`，统一通过 `data/default.IsNotFound` 判定未命中错误。
