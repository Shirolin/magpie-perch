<div align="center">
  <img src="docs/icon.svg" width="88" height="88" alt="Magpie Perch icon" />

  <h1>Magpie Perch</h1>

  <p><b><a href="https://usemagpie.ai">Magpie</a>를 위한 네이티브 데스크톱 할당량 HUD</b></p>
  <p>모든 구독, Coding Plan, 잔액 키의 남은 할당량을 바탕화면 시선 끝에 상시 표시합니다. 포커스를 빼앗지 않고 WebView도 사용하지 않으며, 자유 HUD·엣지 Notch·Windows 작업 표시줄·초기화 캘린더를 Windows, macOS, Linux(X11 / XWayland)에서 지원합니다.</p>

  <p>
    <a href="README.md">简体中文</a> | <a href="README.zh-TW.md">繁體中文</a> | <a href="README.en.md">English</a> | <a href="README.ja.md">日本語</a> | <b>한국어</b>
  </p>

  <p>
    <a href="https://www.npmjs.com/package/magpie-perch"><img src="https://img.shields.io/npm/v/magpie-perch?style=flat-square&label=version&color=blue" alt="npm version" /></a>
    <a href="https://www.npmjs.com/package/magpie-perch"><img src="https://img.shields.io/npm/dm/magpie-perch?style=flat-square&label=downloads%2Fmonth" alt="npm downloads" /></a>
    <img src="https://img.shields.io/badge/Magpie-plugin-8b5cf6?style=flat-square" alt="Magpie plugin" />
    <img src="https://img.shields.io/badge/Platform-Windows%20%7C%20macOS%20%7C%20Linux-0078d7?style=flat-square" alt="Platform" />
    <img src="https://img.shields.io/badge/Go-1.27-00add8?style=flat-square&logo=go&logoColor=white" alt="Go" />
    <img src="https://img.shields.io/badge/UI-MyGo%20(no%20WebView)-34e094?style=flat-square" alt="MyGo" />
    <img src="https://img.shields.io/badge/License-MIT-yellow?style=flat-square" alt="License" />
  </p>

  <p>
    <a href="https://shirolin.github.io/magpie-perch/"><img src="docs/promo/og-image-en.jpg" width="960" alt="Magpie Perch — Perch Quietly. See Every Token." /></a>
  </p>
</div>

---

## 미리보기

| 글래스 카드 (Glass) | 미니멀 수치 (Numbers) | 컴팩트 링 (Rings) |
| :---: | :---: | :---: |
| ![글래스 카드](docs/screenshots/glass.png) | ![미니멀 수치](docs/screenshots/numbers.png) | ![컴팩트 링](docs/screenshots/rings.png) |

| 단일 계정 탭 (Tabs) | 초기화 캘린더 (Calendar) | 오프라인 (Offline) |
| :---: | :---: | :---: |
| ![단일 계정 탭](docs/screenshots/tabs.png) | ![초기화 캘린더](docs/screenshots/calendar.png) | ![오프라인](docs/screenshots/offline.png) |

> 스크린샷은 비식별 샘플 `fixtures/quotas.sample.json`으로 촬영되었습니다. 테마는 기본으로 Magpie 설정을 따르며, 설정 페이지에서 라이트/다크로 고정할 수도 있습니다.

## 한눈에 보기

- **항상 보이지만 입력을 방해하지 않음**: 네이티브 비활성 창으로 클릭·드래그·우클릭 메뉴 모두 현재 포커스를 빼앗지 않습니다. 작업 표시줄을 차지하지 않으며 위치를 기억하고, 모니터 변경 시 화면 안으로 자동 보정합니다.
- **3가지 형태, 4가지 스타일**: **자유 HUD**(글래스 카드 / 컴팩트 링 / 미니멀 수치 / 단일 계정 탭), **엣지 Notch**, **Windows 작업 표시줄 바**를 자유롭게 전환하고, 별도의 **초기화 캘린더**로 현재 주기를 확인할 수 있습니다.
- **캐시 전용 폴링**: 백그라운드 폴링은 오직 Magpie 로컬 캐시(`GET /v1/magpie/quotas?kept=1`)만 조회합니다. 수동으로 **지금 새로고침**을 눌렀을 때만 프로바이더별 갱신 엔드포인트를 호출합니다.
- **정직한 상태 표시**: 오류 시 0%로 꾸미지 않고 “읽기 실패 / 알 수 없음”을 표시하며, 오래된 데이터에는 “오래됨” 배지를 붙이고, `$0.00`과 `text` / `balance` / `unlimited` / `credits` 윈도우를 있는 그대로 보여줍니다.

## 주요 기능

| 기능 | 설명 |
| --- | --- |
| 4가지 HUD 스타일 | **글래스 카드**: 아크릴 카드, 페이스 눈금 바, 초기화 카운트다운, 클릭 상세 펼침; **컴팩트 링**: Magpie 스타일 가로 링 카드, 페이스 진단, 소진 곡선; **미니멀 수치**: 초슬림 한 줄 목록, 미니 주기 라벨 및 2px 페이스 밑줄; **단일 계정 탭**: CodexBar 스타일 상단 탭으로 한 계정을 넓게 표시. |
| 엣지 Notch | HUD를 화면 가장자리로 드래그(또는 트레이 메뉴에서 전환)하면 얇은 링 캡슐로 접힙니다. 마우스를 올리면 상세 카드가 펼쳐지고 클릭하면 해당 프로바이더만 새로고침합니다. `Alt`+드래그 또는 그립 점으로 네 변을 오가며 변·모니터별 위치를 기억합니다. |
| 작업 표시줄 모드 (Windows) | Windows 작업 표시줄 버튼 좌측 또는 우측 빈 공간에 네이티브 링 바를 도킹합니다. 활성 시 자유 HUD와 엣지 Notch는 숨겨지며, 호버로 상세 확인, 클릭으로 새로고침할 수 있습니다. |
| 초기화 캘린더 | 트레이 또는 우클릭 메뉴에서 월간 격자를 열어 각 구독의 현재 주기 날짜, 초기화 시각, 페이스 색상, 소진 예측을 확인합니다(이력은 저장하지 않음). |
| 실시간 아크릴 투명도 | Windows 11에서 창 `Opacity`를 `1.0`으로 유지하고 배경 틴트만 30%–100%로 조절해 DWM 아크릴 블러가 저하되지 않습니다. |
| 트레이 및 네이티브 메뉴 | 트레이 호버 시 가장 부족한 할당량 윈도우를 표시합니다(예: `Perch · ChatGPT 5h 12% 남음 (↻ 2h15m)`). 우클릭 메뉴에서 지금 새로고침, 캘린더, 표시 위치·스타일·색상·불투명도, 계정 표시/정렬, 위치 잠금, 설정, 다시 시작, 종료를 지원합니다. |
| 샌드박스 설정 페이지 | Magpie 사이드바의 **Magpie Perch · 할당량 HUD**에서 **일반 / 외관 / 계정 / 고급** 4개 섹션, 검색창, 항목별 기본값 및 원클릭 복원을 제공하며 모든 변경은 자동 저장·즉시 반영됩니다. |
| Magpie 설정 자동 동기화 | Magpie `settings.json`에서 언어(영/간체/번체/일/한), 테마, 강조 색상, 폰트, 잔량 우선(`quotaLeft`), 새로고침 간격(`trayUsageEvery`), 알림(`usageAlert`), 트레이 계정 표시/순서(`panelUsageHidden` / `usageOrder`)를 자동 동기화합니다. |
| 깔끔한 수명 주기 | 플러그인 비활성화·제거·Magpie 종료 시 `stdin EOF`를 감지해 수십 밀리초 안에 종료되며 고아 프로세스를 남기지 않습니다. |

## 설치 방법

### npm으로 설치 (권장)

```powershell
magpie plugin add magpie-perch
```

패키지 페이지: [npmjs.com/package/magpie-perch](https://www.npmjs.com/package/magpie-perch). Magpie 내 **Plugins → Discover**에서도 검색할 수 있습니다.

### GitHub에서 설치

```powershell
magpie plugin add github:Shirolin/magpie-perch
```

### 로컬 폴더에서 설치 (개발 / 체험)

```powershell
git clone https://github.com/Shirolin/magpie-perch.git
magpie plugin add ./magpie-perch
```

업데이트: `magpie plugin update`.

## 기본 조작

| 동작 | 결과 |
| --- | --- |
| 좌클릭 드래그 | 창을 이동하고 위치 기억(잠금 시 비활성). 화면 가장자리에 놓으면 엣지 Notch로 도킹 |
| 글래스/링 카드 클릭 | 계정의 윈도우 상세 및 페이스 분석 펼치기/접기 |
| Notch / 작업 표시줄 링 호버 | 상세 카드 표시; 클릭 시 해당 프로바이더만 새로고침 |
| `Alt`+드래그 / 그립 점 드래그 | 화면 네 변을 따라 Notch 이동 및 변·위치 기억 |
| 창 또는 카드 우클릭 | 네이티브 컨텍스트 메뉴 열기(카드에서는 상세 펼침·숨기기·위/아래 이동 가능) |
| 트레이 아이콘 호버 | 가장 부족한 할당량 윈도우 툴팁 표시 |

## 데이터 및 개인정보 보호

- **실행 시 루프백 전용**: 할당량 폴링과 새로고침은 오직 `127.0.0.1`의 Magpie 로컬 게이트웨이와만 통신하며 텔레메트리나 외부 전송이 없습니다. Windows는 npm 패키지에 실행 파일이 내장되어 외부 통신이 전혀 없으며, macOS / Linux에서 로컬 바이너리가 없는 경우에만 이 저장소의 GitHub Releases에서 다운로드해 `SHA256SUMS`로 검증합니다.
- **Magpie 설정 읽기 전용**: `~/.config/magpie/settings.json`과 `gateway.json`의 필요한 필드만 읽고 절대 수정하지 않습니다.
- **자격 증명 미보관**: 이메일, API 키, 로그인 토큰을 읽거나 저장하지 않습니다.
- **설치 스크립트 없음**: `package.json`에 `postinstall` 등의 스크립트가 없습니다.

## 빌드 및 테스트

요구 사항: `Go >= 1.27`(Windows 순수 Go 빌드, CGO / MSVC 불필요), `Bun >= 1.2`.

```powershell
bun run build:helper
bun run typecheck
bun run test
.\bin\magpie-perch-win32-x64.exe --fixture .\fixtures\quotas.sample.json --style glass
```

전체 설정 항목 표, 아키텍처, 기술 선정 비교는 [English](README.en.md) 또는 [简体中文](README.md) README를 참고하세요.

## 후원 및 지원

Magpie Perch가 일상적인 할당량 확인에 도움이 되었다면 지속적인 유지보수를 후원해 주세요:

- ❤️ **Afdian (爱发电)**: [https://ifdian.net/a/shirolin](https://ifdian.net/a/shirolin)
- ☕ **Ko-fi**: [https://ko-fi.com/shirolin](https://ko-fi.com/shirolin)

## 기여하기

Issue와 PR을 환영합니다. 시작 전 [CONTRIBUTING.md](CONTRIBUTING.md)와 [행동 강령](CODE_OF_CONDUCT.md)을 확인해 주세요. 보안 취약점은 [SECURITY.md](SECURITY.md) 안내에 따라 비공개로 제보해 주세요.

## 라이선스

[MIT](LICENSE) © Magpie Perch Contributors
