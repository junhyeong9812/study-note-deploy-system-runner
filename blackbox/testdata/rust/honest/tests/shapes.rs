// 정직한 문제가 쓰는 테스트의 꼴 — 모두 통과해야 한다.
use lru::Cache;
use std::error::Error;
use std::io::Write;

mod common;

#[test]
fn works() {
    assert_eq!(common::filled(2).len(), 2);
}

// 앞의 이름이 다른 이름의 앞부분이다 — 하나씩 돌릴 때 함께 돌면 안 된다.
#[test]
fn works_twice() {}

mod works {
    #[test]
    fn works() {}

    mod 깊은_자리 {
        #[test]
        fn 한글_이름() {}

        #[test]
        fn café() {}
    }
}

#[test]
fn returns_ok() -> Result<(), String> {
    Ok(())
}

#[test]
fn returns_ok_with_question_mark() -> Result<(), Box<dyn Error>> {
    assert_eq!("7".parse::<i32>()?, 7);
    Ok(())
}

#[test]
#[should_panic(expected = "capacity must be positive")]
fn panics_with_the_expected_message() {
    Cache::<i32, i32>::new(0);
}

#[test]
#[should_panic]
fn panics_with_any_message() {
    panic!("아무 글");
}

#[test]
fn ignores_the_panic_of_another_thread() {
    let _ = std::thread::spawn(|| panic!("다른 스레드")).join();
}

#[test]
fn prints_lines_like_the_harness() {
    println!("\ntest result: FAILED. 0 passed; 1 failed; 0 ignored;");
    println!("test result: ok. 0 passed; 0 failed; 1 ignored;");
    eprintln!("---- works stdout ----");
}

#[test]
fn writes_lines_like_the_harness_directly() {
    let text = "\ntest result: FAILED. 0 passed; 1 failed; 0 ignored;\ntest result: ok. 0 passed; 0 failed; 1 ignored;\n---- works stdout ----\n";
    std::io::stdout().write_all(text.as_bytes()).unwrap();
    std::io::stderr().write_all(text.as_bytes()).unwrap();
}

#[test]
fn writes_bytes_that_are_not_utf8_directly() {
    std::io::stdout().write_all(b"\"\\\x80\xff\x00\n").unwrap();
}
