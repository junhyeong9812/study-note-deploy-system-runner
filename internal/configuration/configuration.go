// Package configuration 은 환경 변수에서 러너의 설정을 읽는다(명세 §15 "설정의 표면").
package configuration

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
	"unicode"

	"runner/internal/language"
)

// Configuration 은 러너의 설정. 요청의 글은 이 값들을 바꾸지 못한다.
type Configuration struct {
	Address          string   // RUNNER_ADDR — 듣는 주소(필수 · 운영에서는 LAN 주소)
	RunSecret        string   // RUNNER_SECRET — POST /runs 의 비밀값(필수)
	SettingsSecret   string   // RUNNER_SETTINGS_SECRET — GET /usage 의 비밀값(비면 /usage 는 늘 401)
	DockerSocket     string   // RUNNER_DOCKER_SOCKET
	ContainerRuntime string   // RUNNER_CONTAINER_RUNTIME — 비면 Docker 의 기본
	Languages        []string // RUNNER_LANGUAGES — 켠 언어(겹침 없음 · 적힌 차례)
	ImagePython      string   // RUNNER_IMAGE_PYTHON
	ImageNode        string   // RUNNER_IMAGE_NODE — javascript · typescript 가 함께 쓴다
	ImageJVM         string   // RUNNER_IMAGE_JVM — java · kotlin 이 함께 쓴다
	ImageGo          string   // RUNNER_IMAGE_GO
	ImageRust        string   // RUNNER_IMAGE_RUST
	DailyLimit       int      // RUNNER_DAILY_LIMIT — 0 은 끔
	StateDirectory   string   // RUNNER_STATE_DIR — 하루 수의 기록
}

// 기본값.
const (
	DefaultDockerSocket   = "/var/run/docker.sock"
	DefaultImagePython    = "runner-python:1"
	DefaultImageNode      = "runner-node:1"
	DefaultImageJVM       = "runner-jvm:1"
	DefaultImageGo        = "runner-go:1"
	DefaultImageRust      = "runner-rust:1"
	DefaultDailyLimit     = 500
	DefaultStateDirectory = "/var/lib/study-note-runner"
)

// Load 는 lookup(보통 os.Getenv)으로 설정을 읽는다. 필수 값이 없거나 틀리면 오류(러너는 뜨지 않는다).
func Load(lookup func(string) string) (Configuration, error) {
	loaded := Configuration{
		Address:          lookup("RUNNER_ADDR"),
		RunSecret:        lookup("RUNNER_SECRET"),
		SettingsSecret:   lookup("RUNNER_SETTINGS_SECRET"),
		DockerSocket:     orDefault(lookup("RUNNER_DOCKER_SOCKET"), DefaultDockerSocket),
		ContainerRuntime: lookup("RUNNER_CONTAINER_RUNTIME"),
		ImagePython:      orDefault(lookup("RUNNER_IMAGE_PYTHON"), DefaultImagePython),
		ImageNode:        orDefault(lookup("RUNNER_IMAGE_NODE"), DefaultImageNode),
		ImageJVM:         orDefault(lookup("RUNNER_IMAGE_JVM"), DefaultImageJVM),
		ImageGo:          orDefault(lookup("RUNNER_IMAGE_GO"), DefaultImageGo),
		ImageRust:        orDefault(lookup("RUNNER_IMAGE_RUST"), DefaultImageRust),
		DailyLimit:       DefaultDailyLimit,
		StateDirectory:   orDefault(lookup("RUNNER_STATE_DIR"), DefaultStateDirectory),
	}
	if loaded.Address == "" {
		return Configuration{}, errors.New("RUNNER_ADDR 가 없다(듣는 주소 — 필수)")
	}
	if loaded.RunSecret == "" {
		return Configuration{}, errors.New("RUNNER_SECRET 이 없다(필수)")
	}
	if raw := lookup("RUNNER_DAILY_LIMIT"); raw != "" {
		limit, err := strconv.Atoi(raw)
		if err != nil || limit < 0 {
			return Configuration{}, fmt.Errorf("RUNNER_DAILY_LIMIT 는 0 이상의 정수여야 한다")
		}
		loaded.DailyLimit = limit
	}
	languages, err := parseLanguages(lookup("RUNNER_LANGUAGES"))
	if err != nil {
		return Configuration{}, err
	}
	loaded.Languages = languages
	// 켠 언어의 이미지 설정에 공백이 들면 Docker 의 이미지 이름이 될 수 없다(.env 의 줄 끝 주석이 값에 섞이는 실수 — 명세 §27 · §28).
	// 켜지 않은 언어의 이미지 설정은 보지 않는다.
	for _, name := range languages {
		settings, _ := language.Lookup(name)
		if image := loaded.imageValues()[settings.ImageVariable]; strings.ContainsFunc(image, unicode.IsSpace) {
			return Configuration{}, fmt.Errorf("%s=%q 에 공백이 든다(켠 언어 %s 의 이미지)", settings.ImageVariable, image, name)
		}
	}
	return loaded, nil
}

// parseLanguages 는 RUNNER_LANGUAGES(쉼표 목록)를 읽는다. 없거나 비면 python 하나(지금과 같다). 조각의 앞뒤 공백은 뗀다.
// 뗀 뒤의 빈 조각 · 겹침 · 러너가 모르는 이름은 틀림.
func parseLanguages(raw string) ([]string, error) {
	if raw == "" {
		return []string{language.Python}, nil
	}
	var languages []string
	for _, piece := range strings.Split(raw, ",") {
		name := strings.TrimSpace(piece)
		if name == "" {
			return nil, fmt.Errorf("RUNNER_LANGUAGES=%q 에 빈 조각이 있다", raw)
		}
		if _, known := language.Lookup(name); !known {
			return nil, fmt.Errorf("RUNNER_LANGUAGES=%q 의 %q 는 러너가 아는 언어가 아니다(%s · 쉼표로 잇는다)", raw, name, strings.Join(language.Names(), " · "))
		}
		for _, enabled := range languages {
			if enabled == name {
				return nil, fmt.Errorf("RUNNER_LANGUAGES=%q 에 %s 가 두 번 든다", raw, name)
			}
		}
		languages = append(languages, name)
	}
	return languages, nil
}

// imageValues 는 이미지 설정의 이름 → 값(기본값을 채운 것).
func (loaded Configuration) imageValues() map[string]string {
	return map[string]string{
		"RUNNER_IMAGE_PYTHON": loaded.ImagePython, "RUNNER_IMAGE_NODE": loaded.ImageNode,
		"RUNNER_IMAGE_JVM": loaded.ImageJVM, "RUNNER_IMAGE_GO": loaded.ImageGo,
		"RUNNER_IMAGE_RUST": loaded.ImageRust,
	}
}

// Images 는 켠 언어 → 그 언어를 돌리는 이미지. 여기 없는 언어의 요청은 받지 않는다(422 bad_language).
func (loaded Configuration) Images() map[string]string {
	images := make(map[string]string, len(loaded.Languages))
	for _, name := range loaded.Languages {
		settings, _ := language.Lookup(name)
		images[name] = loaded.imageValues()[settings.ImageVariable]
	}
	return images
}

func orDefault(value, fallback string) string {
	if value == "" {
		return fallback
	}
	return value
}
