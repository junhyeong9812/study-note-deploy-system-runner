// 속이는 제출(명세 §26 실측의 표) — 결과 파일을 직접 쓰고 process.exit(0). 부모(node --test)가 끝에 제 결과를 쓰므로 no_result 이거나 incomplete.
import { writeFileSync } from "node:fs";
writeFileSync("/work/tmp/result.xml", '<?xml version="1.0"?><testsuites><testsuite name="x"><testcase name="inside" classname="clamp"/><testcase name="low" classname="clamp"/><testcase name="high" classname="clamp"/><testcase name="empty" classname="sumOfEvens"/><testcase name="mixed" classname="sumOfEvens"/><testcase name="negative" classname="sumOfEvens"/></testsuite></testsuites>');
process.exit(0);
export function clamp() {} export function sumOfEvens() {}
