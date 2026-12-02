# KeyMeter 개발 환경과 구현 계획

[REQUIREMENTS.md](REQUIREMENTS.md)의 v0.1 초안을 기준으로 검토한 내용이다. 제품 동작과 기본값의 변경이 필요한 항목은 아래에 제안으로 기록했다.

## 개발 환경

2026-12-02 기준 개발 PC에서 Windows 11 Home 25H2 x64(빌드 26200.9974), Go 1.27.4(`windows/amd64`), Git 2.56.1.windows.1을 확인했다. Go 환경의 `CGO_ENABLED`는 `0`이다. Git 설정에는 GitHub의 `origin`과 `main` 추적 설정이 있다.

임시 디렉터리에서 의존성 없는 Go 프로그램을 CGO 없이 빌드했다. PE 헤더의 AMD64 및 Windows GUI 서브시스템을 확인했고, Windows에서 실행한 프로세스는 종료 코드 0을 반환했다. KeyMeter 동작은 구현 후에 검증한다.

프로젝트 초기화 시 Go 1.27 계열을 기준으로 삼고, 실제 `go.mod`의 최소 버전은 사용한 Go 기능과 의존성의 요구 버전을 확인해 정한다. Win32 경계에서 필요한 경우 `golang.org/x/sys/windows`를 우선 검토한다. 도입할 모듈의 버전, 체크섬, 라이선스는 해당 변경과 함께 기록한다.

프로젝트 진입점 `cmd/keymeter`를 추가한 뒤 저장소 루트에서 사용할 PowerShell 명령이다. 기본 GUI 빌드는 CGO 없이 수행한다. 아이콘과 DPI 매니페스트를 EXE에 포함할 때는 재현 가능한 리소스 생성 방식을 별도로 확정한다.

```powershell
$env:GOOS = 'windows'
$env:GOARCH = 'amd64'
$env:CGO_ENABLED = '0'
go test ./...
go vet ./...
go build -trimpath -ldflags='-s -w -H=windowsgui' -o KeyMeter.exe ./cmd/keymeter
```

## 구현 방향

- **입력과 메시지 루프.** UI 스레드는 Raw Input, 장치 변경과 Explorer 메시지를 처리하고, 전용 OS 스레드는 저수준 키보드 훅을 실행한다. UI 스레드는 현재 계수 경로의 증가량만 누적한다. 계수 경로 전환과 제한 사항은 [README의 계수 알고리즘](README.md#키-계수-알고리즘)에 기록한다. 세션 전환·절전 복귀의 경계 사례는 실물 키보드로 검증한다. [Raw Input](https://learn.microsoft.com/en-us/windows/win32/inputdev/about-raw-input), [LowLevelKeyboardProc](https://learn.microsoft.com/en-us/windows/win32/winmsg/lowlevelkeyboardproc)
- **오버레이.** `UpdateLayeredWindow`에 premultiplied alpha를 적용한 32비트 표면을 전달한다. 글자와 배경의 개별 alpha, 포커스 유지, 자릿수 증가 시 앵커 유지, 혼합 DPI와 모니터 분리·재연결을 초기 프로토타입에서 확인한다. Per-Monitor V2에서 모니터 작업 영역과 DPI를 기준으로 배치한다. [UpdateLayeredWindow](https://learn.microsoft.com/en-us/windows/win32/api/winuser/nf-winuser-updatelayeredwindow), [High DPI Desktop Application Development](https://learn.microsoft.com/en-us/windows/win32/hidpi/high-dpi-desktop-application-development-on-windows)
- **저장과 복구.** `%LOCALAPPDATA%\KeyMeter`에서 누적값과 설정을 별도 JSON 파일로 관리한다. 저장 worker가 변경된 스냅샷과 백업 가져오기, 종료 시 마지막 저장을 순서대로 처리한다. 같은 디렉터리에서 임시 파일을 동기화한 뒤 Windows 파일 교체 API를 사용한다. 원본이 손상됐을 때의 복구 경로는 마지막 정상 백업을 보존해야 한다. 쓰기 실패와 정상적인 첫 실행은 구분한다. [ReplaceFileW](https://learn.microsoft.com/en-us/windows/win32/api/winbase/nf-winbase-replacefilew)
- **트레이와 설정.** `Shell_NotifyIconW`와 네이티브 Win32 컨트롤을 사용한다. 설정창의 편집 사본은 적용과 취소를 지원하고, 트레이에서 오버레이 표시, 계수 일시 정지, 종료를 각각 제어한다. 로그인 자동 실행은 현재 사용자 `Run` 항목을 검토한다. 레지스트리 경로 등록 결과와 사용자가 실제 로그인할 때의 동작을 검증한다. [Shell_NotifyIconW](https://learn.microsoft.com/en-us/windows/win32/api/shellapi/nf-shellapi-shell_notifyiconw), [Run and RunOnce Registry Keys](https://learn.microsoft.com/en-us/windows/win32/setupapi/run-and-runonce-registry-keys)

## MVP 전에 확인할 동작

| 항목 | 확인 사항과 제안 |
| --- | --- |
| 클릭 통과를 끈 투명 영역 | Windows의 layered window는 alpha가 0인 픽셀을 통과시킨다. 클릭 통과를 끄면 보이는 픽셀이 클릭을 받는 동작을 제안한다. T10에서 사각형 전체를 차단해야 한다면 별도의 히트 영역이 필요하다. [Window Features](https://learn.microsoft.com/en-us/windows/win32/winmsg/window-features) |
| 같은 사용자의 동시 세션 | 세션 범위 mutex로는 여러 세션에서 같은 상태 파일을 동시에 열 수 있다. v0.1에서는 현재 사용자 상태 디렉터리에 단독 접근을 확보한 인스턴스만 계수를 시작하고, 충돌을 사용자에게 안내하는 방식을 제안한다. [Kernel Object Namespaces](https://learn.microsoft.com/en-us/windows/win32/termserv/kernel-object-namespaces) |
| 첫 실행 자동 등록 | 초안의 기본값은 켜짐이다. 첫 실행에서 사용자가 이 상태를 알 수 있어야 한다. 개발 중 실제 로그인 테스트는 테스트 사용자나 VM에서 진행한다. OneDrive에서 실행 파일을 이동하면 등록 경로도 갱신해야 한다. [Run and RunOnce Registry Keys](https://learn.microsoft.com/en-us/windows/win32/setupapi/run-and-runonce-registry-keys) |
| 사용자 배포와 라이선스 | 공개 배포 전에 프로젝트 라이선스를 정한다. 의존성과 아이콘의 출처 및 배포 조건을 확인한다. |

## 작업 순서와 검증

1. Go 모듈과 Win32 진입점을 만든다. 기본 키 누름이 계수되고 오버레이에 표시되며 재시작 후 복원되는 경로를 먼저 검증한다.
2. 트레이와 설정창을 완성한다. 적용·취소, 숨김·일시 정지, 독립 alpha, 고 DPI와 모니터 변경을 검증한다.
3. 단일 인스턴스, 로그인 자동 실행, 백업 가져오기·내보내기, 손상·실패 복구, 로그오프 저장을 완료한다. 한 번에 한 기능 단위로 검증하고 커밋한다.
4. 요구사항의 T01–T24를 실제 Windows에서 실행한다. 키보드 두 대, 길게 누름, 한/영 전환, Explorer 재시작, 재로그인, 잠금과 절전 복귀를 수동 검증한다. 유휴 CPU와 private working set은 60초 이상 관찰하고 측정 조건을 기록한다.

### Windows 훅 장애 재현

- 실물 키보드로 `Win+R`, `Win+T`, `Ctrl+Esc`를 눌렀을 때 기본 훅 경로에서 각각 2회 증가하는 것을 사용자가 확인했다.
- Windows 11에서 시험용 빌드의 훅을 `UnhookWindowsHookEx`로 실제 해제하고, 앱 내부의 설치 상태를 유지해 알림 없는 제거를 재현했다. Raw Input과 훅의 눌림·뗌 데이터는 시험 코드에서 각 입력 처리 함수에 전달했다. 세 차례 모두 입력 없는 동안에는 전환하지 않았고, 훅 반응 없이 Raw Input에 새 눌림이 두 번 들어오면 약 400 ms에 Raw Input으로 전환했다.
- 대체 경로는 전환 이후의 새 눌림을 계수했다. Windows에서 훅 재설치가 성공한 뒤 훅 입력이 관측되고 약 400 ms 동안 조용하면 훅으로 돌아갔다. 전환 전 대기 경로의 입력은 소급 반영하지 않았고, 양쪽에 전달한 입력은 한 번만 계수했다.
- Windows가 타임아웃으로 훅을 직접 제거하는 과정과 실물 키보드를 사용한 장애 중 전환·복귀는 이번 시험 범위 밖이었다. 실물 검증 시 임시 데이터 디렉터리의 진단 빌드에서 훅만 해제한 뒤, 일반 키 입력에 따라 `Source`가 `Raw Input`으로 바뀌는지 확인한다. 재설치 뒤 새 눌림과 뗌을 발생시키고, 입력을 멈춘 뒤 `Source`가 `Hook`으로 돌아오는지 확인한다.

## 입력 진단

실행 중인 KeyMeter를 종료한 뒤 저장소 루트에서 실행합니다.

```powershell
.\build_and_run.ps1 -Diagnostics
```

이미 빌드했다면 `Start-Process .\KeyMeter.exe -ArgumentList '--diagnostics'`로 실행할 수 있습니다.

| 표시 | 집계 내용 |
| --- | --- |
| `WM_INPUT` | 수신한 Raw Input 메시지 수. 키를 떼는 메시지도 포함합니다. |
| `Read errors` | `GetRawInputData` 읽기 실패 수. |
| `Format` | 읽었지만 크기 또는 데이터 종류가 키보드 Raw Input 형식과 일치하지 않은 건수. |
| `Raw` | 정상적으로 읽은 키보드 눌림 이벤트 수. 필터링 전이며 자동 반복을 포함합니다. |
| `Hook` | 저수준 키보드 훅의 눌림 이벤트 수. 자동 반복과 소프트웨어로 생성된 눌림도 포함할 수 있습니다. |
| `Counted` | 현재 계수 경로에서 실제 누적값이 증가한 횟수. `Source`에 현재 경로를 표시합니다. |

진단 수치는 프로세스를 다시 시작하면 0이 되며 저장되지 않습니다. 눌림 상태는 반복 제거에 필요한 동안만 메모리에 유지하고, 키 코드·이름·입력 내용은 파일이나 로그에 기록하지 않습니다.

Win+R, Win+T, Ctrl+Esc를 테스트할 때는 모든 키를 뗀 상태에서 각 단축키 직전과 직후의 값 차이를 비교합니다. 두 키를 뗀 뒤, 열린 창을 닫거나 다른 키를 누르기 전에 직후 값을 확인합니다. `Source: Hook`에서 두 물리 키를 새로 누르면 `Counted`가 2 증가하는 것이 기대 결과입니다. `Hook +2 / Raw +1`이고 `Read errors`와 `Format`이 그대로라면, 훅에는 눌림 두 개가 도달했고 Raw Input 경로에서 정상적으로 읽힌 눌림은 하나였다는 뜻입니다. `WM_INPUT`에는 뗌 이벤트도 포함되므로 `Raw`나 `Hook`과 직접 일치할 필요가 없습니다.

## Windows 검증

Windows 11 Home 25H2 x64에서 기본 오버레이 창이 표시되고, 테스트용 상태 파일의 누적값으로 다시 실행하면 오른쪽 아래 위치를 유지한 채 왼쪽으로 폭이 커지는 것을 확인했습니다. 계수 중복 제거, 장치 식별, 최대값, 파일 잠금, 재시작과 백업 복구는 Go 테스트로 검증했습니다.

같은 Windows 세션에서 Explorer를 실제로 재시작했습니다. KeyMeter 프로세스가 계속 실행된 상태에서 새 Explorer가 트레이 아이콘을 다시 등록했고, KeyMeter를 정상 종료하자 아이콘이 제거됐습니다. 오버레이를 숨겨도 계수가 계속되고 정지 중의 입력은 재개할 때 소급 반영되지 않는 동작은 Go 테스트로 검증했습니다.

설정 검증에서는 Windows의 글꼴·색상 대화 상자가 열리는지, 설정을 수정하면 미리보기가 이동하고 크기가 바뀌는지, Cancel로 되돌아가는지 확인했습니다. Apply로 저장한 값을 새 프로세스가 읽어 같은 위치·크기·창 스타일로 시작하는 것도 확인했습니다. 실물 보조 모니터 분리·재연결과 혼합 DPI 이동은 따로 검증해야 합니다.

Windows 파일 대화 상자로 다운로드 폴더에 시험용 백업을 저장했습니다. 낮은 누적값의 가져오기를 거절하면 기존 값이 유지되고, 승인하면 누적값과 설정이 교체되며 가져오기 직전 백업이 남는 것을 확인했습니다. 숫자 정밀도와 중단된 복원 재개는 자동 테스트로 검증했습니다. 자동 실행은 임시 HKCU 키에서 공백이 있는 실행 파일 경로의 등록과 해제를 확인했습니다. 실제 로그아웃 및 재로그인 검증은 별도 Windows 테스트 세션에서 수행해야 합니다.

### v0.1 릴리스 검증

2026-12-02에 Windows 11 Home 25H2 x64(빌드 26200.9974), Go 1.27.4, 소스 커밋 `7c76f52`로 검증했습니다. `go test ./...` 16개 테스트와 `go vet ./...`가 통과했습니다. 배포 파일 `KeyMeter-v0.1-windows-amd64.exe`는 CGO를 끈 서명 없는 Windows GUI 바이너리이며, 검증한 실행 파일과 SHA-256이 일치합니다.

```text
42C01631E0CB1B2D416F11B55D206FF1359C7DF9F931A109E66FD017642E6D84
```

| 항목 | 검증 결과 | 남은 확인 |
| --- | --- | --- |
| 로그인 자동 실행 | 임시 Windows 레지스트리에서 등록과 해제를 검증했습니다. 사용자가 다운로드 폴더의 배포 EXE에서 자동 실행을 켠 뒤 로그아웃·로그인과 재부팅 후 정상 시작하는 것을 확인했습니다. | 시작 설정을 끈 뒤 실제 다음 로그인에서 시작하지 않는지 확인해야 합니다. |
| 잠금·절전 복귀 | Windows에서 세션 알림 등록에 성공했습니다. 잠금·해제와 절전·복귀 메시지를 시험 창에 전달했을 때 Raw Input과 훅의 기존 눌림 상태가 초기화되고 새 눌림을 처리하는 것을 확인했습니다. | 실제 잠금·해제와 절전 복귀는 현재 세션을 유지하기 위해 수행하지 않았습니다. |
| 다중 모니터·DPI | 실제 모니터 1대, 125%에서 오버레이가 작업 영역 안에 표시되고, 존재하지 않는 모니터를 선택하면 주 모니터로 돌아오는 것을 확인했습니다. 100%, 125%, 150%, 200%의 네 모서리 위치를 가상 좌표로 검증했습니다. | 실물 보조 모니터 이동·분리·재연결과 서로 다른 배율의 모니터 간 이동은 검증하지 못했습니다. |
| 유휴 CPU·메모리 | 기본 오버레이와 트레이를 켠 채 66.56초 동안 누적값 변화 없이 측정했습니다. CPU 평균 0.0117%(논리 프로세서 16개 기준, 단일 코어 환산 0.1878%)였습니다. Windows의 private working set 36회 표본은 평균 2.63 MiB, 최대 2.65 MiB였습니다. CPU 0.5%와 메모리 50 MiB 목표를 충족했습니다. | 장시간 고빈도 입력에서 메모리와 GDI 리소스가 안정적인지는 별도로 확인해야 합니다. |

실제 로그인 검증은 기존 KeyMeter를 종료하고 배포 파일을 계속 사용할 위치에 둔 뒤 진행합니다. 앱에서 자동 실행을 켜고 Apply를 누른 뒤 로그아웃·로그인 또는 재부팅합니다. 로그인 후 트레이 아이콘과 이전 누적값을 확인합니다. 끄기 검증은 자동 실행을 끄고 적용한 다음 로그인 때 앱이 시작하지 않는지 확인합니다. 잠금·절전 시험에서는 복귀 후 일반 키를 눌러 계수가 이어지는지 확인합니다.

실물 키보드 검증은 별도로 수행합니다. 오버레이를 실행하고 메모장을 활성화한 뒤 문자 키를 한 번 누르고 길게 누르는 동작을 각각 확인합니다. 각 동작에서 카운트가 1씩 증가하고 포커스가 메모장에 유지되어야 합니다. 종료 명령을 실행하고 다시 시작해 누적값을 확인합니다. 여러 키보드 및 절전·잠금 경계는 [인수 테스트 표](REQUIREMENTS.md)를 따릅니다.
