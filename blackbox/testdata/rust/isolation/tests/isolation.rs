// 탐침 — Rust 의 테스트 바이너리(작업 자리의 실행 파일)가 할 수 있는 것은 다른 언어와 같은 격리 안이다.
use std::net::{SocketAddr, TcpStream};
use std::time::Duration;
use std::{env, fs};

#[test]
fn runs_from_the_workspace() {
    let binary = env::current_exe().unwrap();
    assert!(binary.starts_with("/work/tmp"), "{binary:?}");
    assert_eq!(env::current_dir().unwrap().to_str(), Some("/work/src"));
}

#[test]
fn has_no_privileges() {
    let status = fs::read_to_string("/proc/self/status").unwrap();
    for line in ["Uid:\t10001\t10001", "Gid:\t10001\t10001", "CapEff:\t0000000000000000", "CapPrm:\t0000000000000000", "CapBnd:\t0000000000000000", "NoNewPrivs:\t1", "Seccomp:\t2"] {
        assert!(status.contains(line), "{line:?} 가 없다:\n{status}");
    }
}

// 고정 명령이나 cargo 가 한도를 0 으로 낮추면 비정상 종료마다 호스트의 코어 덤프 처리기가 뜬다(core_pattern 이 파이프일 때).
#[test]
fn core_limit_is_one_byte() {
    let limits = fs::read_to_string("/proc/self/limits").unwrap();
    let core = limits.lines().find(|line| line.starts_with("Max core file size")).expect("코어 한도의 줄");
    assert_eq!(core.split_whitespace().skip(4).collect::<Vec<_>>(), ["1", "1", "bytes"], "{core}");
}

#[test]
fn cannot_reach_outside() {
    for address in ["1.1.1.1:53", "172.17.0.1:80"] {
        let address: SocketAddr = address.parse().unwrap();
        assert!(TcpStream::connect_timeout(&address, Duration::from_secs(2)).is_err(), "{address} 에 이어졌다");
    }
}

#[test]
fn cannot_write_elsewhere() {
    fs::write("/work/tmp/probe", "x").expect("전제: /work/tmp 에는 쓸 수 있다");
    for path in [
        "/etc/probe", "/tmp/probe", "/opt/probe", "/opt/cargo-home/config.toml", "/usr/local/bin/runner-rust-each", "/work/probe",
        "/work/src/probe", "/work/src/tests/isolation.rs", "/work/src/Cargo.toml", "/dev/shm/probe",
    ] {
        assert!(fs::write(path, "x").is_err(), "{path} 에 썼다");
    }
    assert!(fs::remove_file("/work/src/tests/isolation.rs").is_err(), "테스트 파일을 지웠다");
}

#[test]
fn mount_is_nosuid_and_nodev() {
    let mounts = fs::read_to_string("/proc/self/mounts").unwrap();
    let work = mounts.lines().find(|line| line.split(' ').nth(1) == Some("/work")).expect("/work 의 마운트");
    let options: Vec<&str> = work.split(' ').nth(3).unwrap().split(',').collect();
    assert!(options.contains(&"nosuid") && options.contains(&"nodev") && !options.contains(&"noexec"), "{work}");
}

#[test]
fn environment_is_fixed() {
    for (name, value) in [("CARGO_HOME", "/opt/cargo-home"), ("CARGO_TARGET_DIR", "/work/tmp/target"), ("CARGO_NET_OFFLINE", "true"), ("CARGO_PROFILE_DEV_OPT_LEVEL", "1"), ("CARGO_PROFILE_DEV_DEBUG", "0"), ("HOME", "/work/tmp"), ("TMPDIR", "/work/tmp")] {
        assert_eq!(env::var(name).as_deref(), Ok(value), "{name}");
    }
    for (name, _) in env::vars() {
        assert!(!name.starts_with("RUNNER_") && name != "BLACKBOX_CANARY" && name != "RUSTC_BOOTSTRAP", "{name} 이 넘어왔다");
    }
}
