// Atlas 全局迁移配置：统一管理主库（master）与产品子库（product）的版本化 SQL 迁移。
// 日常变更流程：
//   1. 在对应 migrations/<scope>/ 目录新增版本化 SQL 或通过 `atlas migrate diff` 生成；
//   2. 运行 `atlas migrate hash --dir file://migrations/<scope>` 刷新 atlas.sum；
//   3. 通过 `task migration:run`（底层调用 atlasexec -> atlas migrate apply）受控执行迁移。

variable "master_url" {
  type    = string
  default = getenv("ATLAS_MASTER_URL")
}

variable "product_url" {
  type    = string
  default = getenv("ATLAS_PRODUCT_URL")
}

variable "dev_url" {
  type    = string
  default = getenv("ATLAS_DEV_URL")
}

env "master" {
  url = var.master_url
  dev = var.dev_url
  migration {
    dir = "file://migrations/master"
  }
  format {
    migrate {
      diff = "{{ sql . \"  \" }}"
    }
  }
}

env "product" {
  url = var.product_url
  dev = var.dev_url
  migration {
    dir = "file://migrations/product"
  }
  format {
    migrate {
      diff = "{{ sql . \"  \" }}"
    }
  }
}
