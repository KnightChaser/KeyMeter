# KeyMeter

KeyMeter는 Windows 11에서 키 누름 횟수를 누적하고 작은 오버레이에 표시하는 오프라인 데스크톱 유틸리티입니다. 입력 내용은 기록하지 않으며, 누적 횟수는 사용자 PC에 저장합니다.

- [요구사항 및 인수 테스트](REQUIREMENTS.md)
- [개발 환경 및 구현 계획](DEVELOPMENT.md)
- [저장소 작업 지침](AGENTS.md)

## 빌드와 실행

Windows 11 x64와 Go 1.27 이상이 필요합니다. 저장소 루트에서 PowerShell 명령을 실행합니다.

```powershell
.\build_and_run.ps1
```

스크립트는 테스트와 정적 검사를 통과하면 Windows x64 실행 파일을 빌드하고 실행합니다. 다시 빌드하기 전에 실행 중인 KeyMeter를 종료합니다. 개별 명령은 다음과 같습니다.

```powershell
$env:CGO_ENABLED = '0'
go test ./...
go vet ./...
go build -trimpath -ldflags='-s -w -H=windowsgui' -o KeyMeter.exe ./cmd/keymeter
Start-Process .\KeyMeter.exe
```

알림 영역에서 KeyMeter 아이콘에 마우스를 올리면 현재 누적값과 계수 상태가 표시됩니다. 아이콘을 오른쪽 클릭하면 메뉴가 열립니다. 아이콘이 바로 보이지 않으면 숨겨진 아이콘 목록을 확인하세요.

- **Hide overlay / Show overlay**는 오버레이 표시만 바꿉니다.
- **Settings…**에서 글꼴·크기·굵기, 글자와 배경 색상, 투명도, 항상 위·클릭 통과, 표시 모니터와 위치를 바꿀 수 있습니다.
- **Pause counting / Resume counting**은 계수를 멈추고 다시 시작합니다. 일시 정지 중에 누른 키는 소급해서 더하지 않습니다.
- **Exit KeyMeter**는 최신 누적값을 저장하고 앱을 종료합니다. PowerShell에서 `Start-Process .\KeyMeter.exe -ArgumentList '--quit' -Wait`로도 종료할 수 있습니다.

Explorer가 다시 시작되면 트레이 아이콘을 재등록합니다. 로그인 자동 실행은 후속 구현 범위입니다.

### 오버레이 설정

설정값을 바꾸면 오버레이에 미리 표시됩니다. **Apply**는 저장하고 설정 창을 유지합니다. **OK**는 저장하고 닫습니다. **Cancel**이나 창 닫기는 마지막으로 적용한 값으로 돌아갑니다. 숨겨 둔 오버레이는 설정 창이 열려 있는 동안 미리보기로 표시됩니다.

색상은 HEX 값이나 Windows 색상 선택기로 정합니다. 투명도는 전체 오버레이에 적용되며 배경 불투명도는 따로 조절합니다. 모니터는 Windows가 제공하는 디스플레이 이름으로 저장합니다. 선택한 디스플레이가 없으면 기본 모니터에 표시하고 기존 선택값은 보존합니다. 위치는 모니터의 작업 영역 모서리와 여백으로 정합니다.

설정은 `%LOCALAPPDATA%\KeyMeter\config.json`에 저장되며 재실행 후 복원됩니다. **Restore defaults**는 외관과 위치의 기본값을 미리 표시합니다. 저장하려면 Apply 또는 OK를 누릅니다.

상태는 `%LOCALAPPDATA%\KeyMeter\state.json`에 저장됩니다. 변경된 카운트는 약 1초마다 쓰고 정상 종료 시 마지막 값도 저장합니다. 강제 종료나 전원 차단 시 마지막 저장 이후 입력이 유실될 수 있습니다. JSON을 외부 도구에서 편집하면 큰 정수의 정밀도가 손실될 수 있습니다.

## 키 계수 알고리즘

기본 경로는 Windows 저수준 키보드 훅(`WH_KEYBOARD_LL`)입니다. 콜백은 전용 OS 스레드에서 실행되고 모든 이벤트를 Windows 훅 체인에 전달합니다. 일반 눌림과 시스템 눌림에 같은 규칙을 적용합니다. Windows가 주입된 입력으로 표시한 이벤트를 제외한 뒤, 스캔 코드와 확장 키 플래그로 눌림 상태를 구분합니다. 처음 누를 때만 1을 더하고, 떼면 눌림 상태를 지웁니다. 문자 변환이나 키 이름 조회는 하지 않습니다.

Raw Input은 장치별 눌림 상태를 계속 갱신합니다. 훅이 설치되지 않았거나, 훅 활동 없이 Raw Input에 새 눌림이 두 번 이상 들어오고 첫 감지부터 400 ms가 지나면 Raw Input으로 전환합니다. 필요할 때 최대 5초에 한 번 훅 설치를 재시도합니다. 재설치된 훅에서 실제 입력이 다시 관측되고 두 경로에 눌린 키가 없는 상태에서 400 ms 동안 입력이 조용하면 훅으로 돌아갑니다. 오버레이의 `Raw Input fallback`은 Raw Input 계수 중이라는 표시입니다.

```mermaid
flowchart TD
    A["Windows 키보드 이벤트"] --> H["저수준 훅 · 전용 스레드"]
    A --> R["Raw Input · 장치별 상태"]
    H --> K["주입 입력 제외 · 첫 눌림만 집계"]
    R --> D["장치별 첫 눌림 집계 · 훅 활동 감시"]
    K --> M{"현재 계수 경로"}
    D --> M
    M -->|"훅 사용 중"| HC["훅의 새 눌림만 반영"]
    M -->|"Raw Input 대체 중"| RC["Raw Input의 새 눌림만 반영"]
    HC --> T["누적값 · 오버레이 · 저장"]
    RC --> T
    HC -.->|"훅 설치 실패 또는 활동 중단 의심"| RC
    RC -.->|"훅 재설치 · 입력 확인 · 유휴 경계"| HC
```

두 경로를 동시에 합산하지 않습니다. 전환 전에 대기 경로에 쌓인 이벤트는 소급해서 더하지 않으므로, 장애 감지 전이나 전환 경계의 입력은 일부 누락될 수 있습니다. Windows는 지연된 훅을 알림 없이 제거할 수 있어 Raw Input의 새 눌림으로 간접 감지합니다. 훅에는 장치 식별자가 없어 여러 키보드에서 같은 키를 겹쳐 누르는 경우는 자동 반복과 구분하기 어렵습니다. [LowLevelKeyboardProc](https://learn.microsoft.com/en-us/windows/win32/winmsg/lowlevelkeyboardproc), [KBDLLHOOKSTRUCT](https://learn.microsoft.com/en-us/windows/win32/api/winuser/ns-winuser-kbdllhookstruct), [RAWINPUTHEADER](https://learn.microsoft.com/en-us/windows/win32/api/winuser/ns-winuser-rawinputheader)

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

실물 키보드 검증은 별도로 수행합니다. 오버레이를 실행하고 메모장을 활성화한 뒤 문자 키를 한 번 누르고 길게 누르는 동작을 각각 확인합니다. 각 동작에서 카운트가 1씩 증가하고 포커스가 메모장에 유지되어야 합니다. 종료 명령을 실행하고 다시 시작해 누적값을 확인합니다. 여러 키보드 및 절전·잠금 경계는 [인수 테스트 표](REQUIREMENTS.md)를 따릅니다.
