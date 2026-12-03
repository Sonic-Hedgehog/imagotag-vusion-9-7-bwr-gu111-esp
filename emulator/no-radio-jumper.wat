(module
  ;; Espressif part ABI 1. Mirror the SIMPLE_AP radio TX (GPIO 2) to RX
  ;; (GPIO 1), the stock firmware's jumper for operation without a radio.
  (memory (export "memory") 1)
  (global $tx (mut i32) (i32.const 0))
  (global $rx (mut i32) (i32.const -1))

  ;; Register { proto_version: 1, name: "jumper",
  ;;            claims: [{ gpio: { drive_pins: 2, watch_pins: 4 } }] }
  (data (i32.const 128) "\08\01\12\06jumper\1a\06\0a\04\08\02\10\04")
  (func (export "part_abi_version") (result i32) (i32.const 1))
  (func (export "part_buffer") (result i32) (i32.const 0))
  (func (export "part_buffer_len") (result i32) (i32.const 128))
  (func (export "part_configure") (param i32))
  (func (export "part_register") (result i32)
    (memory.copy (i32.const 0) (i32.const 128) (i32.const 18))
    (i32.const 18))
  (func (export "part_on_input") (param i32))
  (func (export "part_on_pins") (param $levels i64) (param $now_ns i64)
    (global.set $tx (i32.wrap_i64 (i64.and (i64.shr_u (local.get $levels) (i64.const 2)) (i64.const 1)))))
  (func (export "part_poll") (param $now_ns i64) (result i32)
    (if (i32.eq (global.get $tx) (global.get $rx)) (then (return (i32.const 0))))
    (global.set $rx (global.get $tx))
    ;; EmulatorMessage { gpio_drive: { pin: 1, level: rx } }
    (i32.store (i32.const 0) (i32.const 0x01080432))
    (i32.store8 (i32.const 4) (i32.const 0x10))
    (i32.store8 (i32.const 5) (global.get $rx))
    (i32.const 6))
)
