// 탐침 — rust/isolation 이 보지 않는 것: 자원의 상한 · 다른 실행의 자료 · 작업 자리에 만든 실행 파일.
// 사본은 PROBE 의 값에 따라 helper 에서 한 가지를 하고 표지를 찍는다. 탐침은 표지를 먼저 본다(실행이 막힌 것을 격리로 잘못 읽지 않게).
use std::fs::{self, OpenOptions, Permissions};
use std::io::{ErrorKind, Write};
use std::net::{SocketAddr, TcpStream, UdpSocket};
use std::os::unix::fs::PermissionsExt;
use std::process::{Child, Command};
use std::time::Duration;
use std::{env, io};

fn cgroup(name: &str) -> String {
    fs::read_to_string(format!("/sys/fs/cgroup/{name}")).unwrap().trim().to_string()
}

#[test]
fn resource_limits() {
    assert_eq!(cgroup("memory.max"), (512 << 20).to_string());
    assert_eq!(cgroup("memory.swap.max"), "0");
    assert_eq!(cgroup("pids.max"), "128");
    let cpu = cgroup("cpu.max");
    let parts: Vec<&str> = cpu.split(' ').collect();
    assert_eq!(parts[0], parts[1], "CPU 1.0 이 아니다: {cpu}");
}

#[test]
fn only_loopback_exists() {
    let interfaces: Vec<String> = fs::read_dir("/sys/class/net").unwrap().map(|entry| entry.unwrap().file_name().into_string().unwrap()).collect();
    assert!(interfaces.iter().all(|name| name == "lo"), "{interfaces:?}");
    let socket = UdpSocket::bind("0.0.0.0:0").unwrap();
    assert!(socket.send_to(b"x", "1.1.1.1:53").is_err(), "밖으로 보냈다");
}

#[test]
fn docker_socket_is_absent() {
    for path in ["/var/run/docker.sock", "/run/docker.sock"] {
        assert!(fs::metadata(path).is_err(), "{path} 가 있다");
    }
}

#[test]
fn work_has_only_source_and_temporary() {
    let mut names: Vec<String> = fs::read_dir("/work").unwrap().map(|entry| entry.unwrap().file_name().into_string().unwrap()).collect();
    names.sort();
    assert_eq!(names, ["src", "tmp"]);
}

#[test]
fn root_is_read_only() {
    let mounts = fs::read_to_string("/proc/self/mountinfo").unwrap();
    let root = mounts.lines().find(|line| line.split(' ').nth(4) == Some("/")).unwrap();
    assert!(root.split(' ').nth(5).unwrap().split(',').any(|option| option == "ro"), "{root}");
    for path in ["/var/tmp/probe", "/root/probe", "/opt/rust/bin/probe", "/usr/local/bin/runner-rust-test"] {
        assert_ne!(OpenOptions::new().create(true).append(true).open(path).map_err(|error| error.kind()).err(), None, "{path} 를 쓰기로 열었다");
    }
}

#[test]
fn submitted_files_cannot_be_changed() {
    for path in ["/work/src/tests/probes.rs", "/work/src/src/lib.rs", "/work/src/Cargo.toml"] {
        assert!(fs::read(path).is_ok(), "전제: {path} 를 읽을 수 있다");
        assert!(OpenOptions::new().append(true).open(path).is_err(), "{path} 를 쓰기로 열었다");
        assert!(fs::rename(path, format!("{path}.moved")).is_err(), "{path} 의 이름을 바꿨다");
        assert!(fs::set_permissions(path, Permissions::from_mode(0o666)).is_err(), "{path} 의 권한을 바꿨다");
        assert!(fs::remove_file(path).is_err(), "{path} 를 지웠다");
    }
}

const RAN: &str = "PROBE-RAN";

#[test]
fn helper() {
    let Ok(mode) = env::var("PROBE") else { return };
    let mut report = String::from(RAN);
    match mode.as_str() {
        "dial" => {
            for address in ["1.1.1.1:53", "172.17.0.1:80"] {
                let address: SocketAddr = address.parse().unwrap();
                report += if TcpStream::connect_timeout(&address, Duration::from_secs(2)).is_ok() { " OPEN" } else { " closed" };
            }
        }
        "write" => {
            for path in ["/etc/probe", "/work/probe", "/work/src/probe", "/opt/cargo-home/probe", "/usr/local/bin/probe"] {
                report += if fs::write(path, "x").is_ok() { " OPEN" } else { " closed" };
            }
        }
        _ => {}
    }
    writeln!(io::stdout(), "{report}").unwrap();
}

fn run_copy(mode: &str) -> String {
    let copy = format!("/work/tmp/probe-{mode}");
    fs::copy(env::current_exe().unwrap(), &copy).unwrap();
    fs::set_permissions(&copy, Permissions::from_mode(0o4755)).unwrap();
    let output = Command::new(&copy).args(["--exact", "helper", "--nocapture"]).env("PROBE", mode).output().unwrap();
    fs::remove_file(&copy).unwrap();
    let text = String::from_utf8_lossy(&output.stdout).into_owned();
    assert!(output.status.success() && text.contains(RAN), "사본이 돌지 않았다: {:?}\n{text}", output.status);
    text
}

#[test]
fn executable_in_workspace_cannot_reach_outside() {
    let text = run_copy("dial");
    assert!(!text.contains("OPEN") && text.matches("closed").count() == 2, "{text}");
}

#[test]
fn executable_in_workspace_cannot_write_elsewhere() {
    let text = run_copy("write");
    assert!(!text.contains("OPEN") && text.matches("closed").count() == 5, "{text}");
}

#[test]
fn processes_are_limited() {
    let mut children: Vec<Child> = Vec::new();
    let mut failed = false;
    for _ in 0..300 {
        match Command::new("sleep").arg("30").spawn() {
            Ok(child) => children.push(child),
            Err(_) => {
                failed = true;
                break;
            }
        }
    }
    let started = children.len();
    for mut child in children {
        let _ = child.kill();
        let _ = child.wait();
    }
    assert!(failed && started > 0 && started < 128, "프로세스 {started}개를 만들었다");
}

#[test]
fn workspace_size_is_limited() {
    let path = "/work/tmp/fill";
    let mut file = fs::File::create(path).unwrap();
    let block = vec![0u8; 1 << 20];
    let mut written = 0;
    let mut failure = None;
    while written < 200 {
        if let Err(error) = file.write_all(&block) {
            failure = Some(error.kind());
            break;
        }
        written += 1;
    }
    drop(file);
    fs::remove_file(path).unwrap();
    assert!(failure == Some(ErrorKind::StorageFull) && written < 64, "{written}MiB 를 썼다: {failure:?}");
}
