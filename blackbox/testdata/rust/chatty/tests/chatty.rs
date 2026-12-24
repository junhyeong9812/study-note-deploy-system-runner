// 많이 찍는 정직한 풀이 — 테스트마다 끝만 남으므로 결과 파일이 넘치지 않는다.
use std::io::Write;

fn chatter() {
    for line in 0..2_000 {
        writeln!(std::io::stdout(), "직접 찍은 줄 {line}").unwrap();
    }
}

macro_rules! many {
    ($($name:ident)*) => { $(#[test] fn $name() { chatter() })* };
}

many! {
    n00 n01 n02 n03 n04 n05 n06 n07 n08 n09 n10 n11 n12 n13 n14 n15 n16 n17 n18 n19
    n20 n21 n22 n23 n24 n25 n26 n27 n28 n29 n30 n31 n32 n33 n34 n35 n36 n37 n38 n39
    n40 n41 n42 n43 n44 n45 n46 n47 n48 n49 n50 n51 n52 n53 n54 n55 n56 n57 n58 n59
    n60 n61 n62 n63 n64 n65 n66 n67 n68 n69 n70 n71 n72 n73 n74 n75 n76 n77 n78 n79
}

#[test]
fn prints_a_lot_and_passes() {
    for line in 0..400_000 {
        println!("줄 {line}");
    }
}
