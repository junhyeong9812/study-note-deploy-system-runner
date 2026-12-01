// Package configuration 은 환경 변수에서 러너의 설정을 읽는다(명세 §15 "설정의 표면").
package configuration

import (
	"errors"
	"fmt"
	"strconv"
)

// Configuration 은 러너의 설정. 요청의 글은 이 값들을 바꾸지 못한다.
type Configuration struct {
	Address          string // RUNNER_ADDR — 듣는 주소(필수 · 운영에서는 LAN 주소)
	RunSecret        string // RUNNER_SECRET — POST /runs 의 비밀값(필수)
	SettingsSecret   string // RUNNER_SETTINGS_SECRET — GET /usage 의 비밀값(비면 /usage 는 늘 401)
	DockerSocket     string // RUNNER_DOCKER_SOCKET
	ContainerRuntime string // RUNNER_CONTAINER_RUNTIME — 비면 Docker 의 기본
	ImagePython      string // RUNNER_IMAGE_PYTHON
	DailyLimit       int    // RUNNER_DAILY_LIMIT — 0 은 끔
	StateDirectory   string // RUNNER_STATE_DIR — 하루 수의 기록
}

// 기본값.
const (
	DefaultDockerSocket   = "/var/run/docker.sock"
	DefaultImagePython    = "runner-python:1"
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
	return loaded, nil
}

func orDefault(value, fallback string) string {
	if value == "" {
		return fallback
	}
	return value
}
