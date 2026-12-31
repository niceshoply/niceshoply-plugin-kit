use serde_json::{json, Value};
use std::slice;

const MAX_OUTPUT: usize = 64 * 1024;

#[no_mangle]
pub extern "C" fn alloc(size: i32) -> i32 {
    if size <= 0 { return 0; }
    let mut buffer = vec![0u8; size as usize];
    let pointer = buffer.as_mut_ptr();
    std::mem::forget(buffer);
    pointer as i32
}

/// # Safety
/// The host must pass a pointer and length previously returned by alloc or invoke.
#[no_mangle]
pub unsafe extern "C" fn dealloc(pointer: i32, size: i32) {
    if pointer != 0 && size > 0 {
        drop(Vec::from_raw_parts(pointer as *mut u8, size as usize, size as usize));
    }
}

/// # Safety
/// The host must provide a valid UTF-8 JSON input buffer owned by this module.
#[no_mangle]
pub unsafe extern "C" fn invoke(pointer: i32, length: i32) -> i64 {
    let input = slice::from_raw_parts(pointer as *const u8, length as usize);
    let output = match serde_json::from_slice::<Value>(input) {
        Ok(value) => evaluate(value),
        Err(error) => json!({"ok": false, "error": {"code": "INVALID_ARGUMENT", "message": error.to_string()}}),
    };
    let mut bytes = serde_json::to_vec(&output).unwrap_or_else(|_| b"{\"ok\":false}".to_vec());
    if bytes.len() > MAX_OUTPUT || bytes.len() > u32::MAX as usize {
        bytes = b"{\"ok\":false,\"error\":{\"code\":\"RESOURCE_EXHAUSTED\",\"message\":\"output exceeds 64 KiB\"}}".to_vec();
    }
    let length = bytes.len() as u32;
    let pointer = bytes.as_mut_ptr() as u32;
    std::mem::forget(bytes);
    (((pointer as u64) << 32) | length as u64) as i64
}

fn evaluate(envelope: Value) -> Value {
    if envelope.get("hook").and_then(Value::as_str) != Some("checkout.fee") {
        return json!({"ok": false, "error": {"code": "INVALID_ARGUMENT", "message": "only checkout.fee is supported"}});
    }
    let subtotal = envelope.pointer("/input/subtotalMinor").and_then(Value::as_i64).unwrap_or(0);
    let amount = if subtotal >= 10_000 { 0 } else { 500 };
    json!({
        "ok": true,
        "output": {"fees": [{"code": "small-order", "label": "Small order fee", "amountMinor": amount}]},
        "explanation": [{"code": "DETERMINISTIC_FEE", "message": "fee is zero at subtotal >= 10000 minor units"}]
    })
}

#[cfg(test)]
mod tests {
    use super::*;
    #[test]
    fn fee_is_deterministic() {
        let value = json!({"hook":"checkout.fee","input":{"subtotalMinor":10000}});
        assert_eq!(evaluate(value)["output"]["fees"][0]["amountMinor"], 0);
    }
}
