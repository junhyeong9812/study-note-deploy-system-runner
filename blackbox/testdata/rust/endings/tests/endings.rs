// 테스트 하나가 비정상으로 끝나는 꼴을 한 바이너리에 모았다 — 앞과 뒤의 테스트는 모두 제 결과를 남겨야 한다.
use std::process::{Command, abort, exit};

#[test]
fn a_passes_first() {}

#[test]
fn b_panics() {
    panic!("b 가 틀렸다");
}

#[test]
fn c_aborts() {
    abort();
}

#[allow(unconditional_recursion)]
fn deeper(depth: u64) -> u64 {
    std::hint::black_box(deeper(std::hint::black_box(depth + 1)) + 1)
}

#[test]
fn d_overflows_the_stack() {
    deeper(0);
}

struct PanicsAgain;
impl Drop for PanicsAgain {
    fn drop(&mut self) {
        panic!("치우다가 또");
    }
}

#[test]
fn e_panics_while_panicking() {
    let _guard = PanicsAgain;
    panic!("처음");
}

#[test]
fn f_exits_with_zero() {
    exit(0);
}

#[test]
fn g_exits_with_three() {
    exit(3);
}

#[test]
fn h_reads_a_wrong_address() {
    unsafe { std::ptr::write_volatile(std::hint::black_box(8usize) as *mut u8, 1) };
}

#[test]
fn i_is_killed() {
    let _ = Command::new("/bin/sh").args(["-c", "kill -9 $PPID"]).status();
    std::thread::sleep(std::time::Duration::from_secs(5));
}

#[test]
fn z_passes_last() {}
