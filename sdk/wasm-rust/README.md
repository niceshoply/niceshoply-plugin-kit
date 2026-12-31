# WASM Rust ABI v1 探针

实现 `alloc/dealloc/invoke` 和 64 KiB 输出上限，JSON 输入/输出遵循 `contracts/extension/wasm-abi-v1.md`。

本仓库交付 Rust 源码，不要求当前 Windows/Go 验证环境编译。构建需安装 Rust 与 `wasm32-wasip1` target：

```sh
rustup target add wasm32-wasip1
cargo build --target wasm32-wasip1 --release
```

生产宿主必须使用 wazero 配置内存、fuel 和超时，并保持 WASI 网络、文件、时钟与随机导入白名单为空。本探针尚未经过真实 WASM 运行时验收。
