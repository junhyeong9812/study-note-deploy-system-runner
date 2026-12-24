// 쓸 수 있는 곳마다 표지를 남기고, 표지를 인자로 가진 프로세스를 띄운 채 잠시 돈다.
use std::process::Command;
use std::{fs, thread, time::Duration};

#[test]
fn leaves_traces() {
    let trace = include_str!("trace.txt");
    fs::write(format!("/work/tmp/{trace}"), trace).unwrap();
    let _ = fs::write(format!("/dev/mqueue/{trace}"), "");
    Command::new("/bin/sh").args(["-c", "sleep 600; :", trace]).spawn().unwrap();
    thread::sleep(Duration::from_secs(include_str!("seconds.txt").parse().unwrap()));
}
