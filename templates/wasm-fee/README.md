# __PLUGIN_NAME__

WASM 计价函数探针。`src/lib.rs` 导出 `alloc/dealloc/invoke`，接收 JSON 信封并返回整数金额的费用结果；输出上限 64 KiB。

需要 Rust 工具链与 `wasm32-wasip1` target：

```sh
rustup target add wasm32-wasip1
cargo build --target wasm32-wasip1 --release
cp target/wasm32-wasip1/release/wasm_fee.wasm module.wasm
```

本任务环境不执行 Rust 编译。没有 `module.wasm` 时，工具链仅做源码级 Manifest/场景自检；生产安装前必须编译模块并在真实 wazero 宿主验证导入白名单、fuel、内存和超时限制。
