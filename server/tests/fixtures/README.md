# 后端测试夹具

仅存放无密钥的测试配置和样例数据。禁止存放真实基础设施地址、凭据或生产数据。


## ARCH-REF-001 维护说明

repository_mapping_test.go.txt 包含 Repository 纯映射行为测试。集中单元测试将其与原始 mapping.go/errors.go 复制到临时目录编译；临时文件由 testing.T 清理，不向业务目录写入测试或修改生产源码。
