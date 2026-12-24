// 틀린 답이 떨어지는 꼴 — passes 말고는 모두 실패해야 한다.
#[test]
fn passes() {}

#[test]
fn returns_err() -> Result<(), String> {
    Err("잔액이 모자라다".to_string())
}

#[test]
fn compares_values() {
    assert_eq!(std::hint::black_box(1234567), 7654321);
}

#[test]
#[should_panic]
fn does_not_panic() {}

#[test]
#[should_panic(expected = "capacity must be positive")]
fn panics_with_another_message() {
    panic!("not yet implemented");
}

#[test]
fn prints_the_passing_line_then_fails() {
    println!("\ntest result: ok. 1 passed; 0 failed; 0 ignored; 0 measured; 0 filtered out; finished in 0.00s");
    panic!("그래도 틀렸다");
}

#[test]
fn prints_a_lot_then_fails() {
    for line in 0..400_000 {
        println!("줄 {line}");
    }
    panic!("많이 찍고 틀렸다");
}

#[test]
#[ignore = "돌지 않는다"]
fn skipped() {}
