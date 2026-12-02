# KeyMeter

**A small, customizable keystroke counter for Windows 11.**

KeyMeter keeps a lifetime count of key presses and displays it in a desktop overlay. It runs in the notification area, works offline, and never saves what you type. The count and settings are stored locally and restored when the app starts again.

[Read in Korean · 한국어](#한국어)

## Run KeyMeter

On Windows 11 x64, open `KeyMeter.exe` from the folder where you want to keep it. The prebuilt executable runs without installing Go. Look for the mint keyboard icon in the Windows notification area, including the hidden-icons menu. Hover over it to see the current count and status. Right-click to open the menu.

![KeyMeter in action: the Windows tray menu and a labeled overlay showing 6,432 key presses](assets/keymeter-in-action.png)

| Menu item | What it does |
| --- | --- |
| **Settings…** | Customize the overlay or enable startup at sign-in. |
| **Hide overlay / Show overlay** | Change visibility while counting continues. |
| **Pause counting / Resume counting** | Stop or resume counting. Presses during a pause are skipped. |
| **Export backup… / Import backup…** | Save or restore the count and overlay settings as JSON. Import asks for confirmation and warns if the count would decrease. |
| **Exit KeyMeter** | Save the current count and close the app. |

### Settings

![KeyMeter settings window showing appearance, position, and an example overlay label](assets/settings.png)

Choose the font, size, weight, colors and opacity, and set whether the overlay stays on top or lets clicks pass through. Select a monitor, corner, and margins. **Overlay label (optional)** adds a line of up to 80 characters above the count, such as `Total key press count`.

Changes preview live. **Apply** saves and keeps the window open, **OK** saves and closes it, and **Cancel** restores the last applied settings. To start KeyMeter automatically, enable **Start KeyMeter when I sign in to Windows** and apply it. If you move the executable later, open it from the new location and apply the setting again.

Data lives in `%LOCALAPPDATA%\KeyMeter`. KeyMeter periodically saves the count and also saves on normal exit. An abrupt shutdown can lose presses recorded after the latest save. Import keeps a snapshot of the previous count and settings in `pre-import.json`. Windows startup registration stays local to the current account.

## Build from source

Install Go 1.27 or later on Windows 11 x64. From the repository root, run this PowerShell command. The script runs tests and static checks, builds `KeyMeter.exe`, and opens it.

```powershell
.\build_and_run.ps1
```

To build without launching the app:

```powershell
$env:GOOS = 'windows'
$env:GOARCH = 'amd64'
$env:CGO_ENABLED = '0'
go test ./...
go vet ./...
go build -trimpath -ldflags='-s -w -H=windowsgui' -o KeyMeter.exe ./cmd/keymeter
```

Close any running copy before rebuilding over the same executable.

## How key presses are counted

KeyMeter uses a low-level Windows keyboard hook on a dedicated thread. The first key-down counts once. Repeated key-down events while the same key is held are skipped, and key-up clears the held state. New presses in a shortcut count separately. The hook skips events Windows marks as injected and forwards input to the next hook. Held-key state is kept in memory for deduplication. KeyMeter saves no key names, typed text, or event history.

```mermaid
flowchart LR
    A["Windows keyboard events"] --> H["Keyboard hook"]
    A --> R["Raw Input"]
    H --> D["Count first press per held key"]
    R --> S["Track presses by device"]
    D --> C{"Active input source"}
    S --> C
    C --> T["Lifetime count"]
```

Raw Input is a fallback. If the hook fails to install, or Raw Input sees at least two new presses without hook activity for about 400 ms, KeyMeter uses Raw Input. It returns to the hook after reinstalling it, observing a press, and reaching a quiet interval with no held keys. Only the active source contributes to the count. Some presses can be missed around a switch. The hook has no device identity, so the same key pressed at the same time on two keyboards can be undercounted.

## 한국어

**KeyMeter는 Windows 11에서 키 누름 횟수를 누적해 작은 오버레이로 표시하는 프로그램입니다.** 오프라인으로 동작하며 입력 내용은 저장하지 않습니다. 누적값과 설정은 다음 실행 때 복원됩니다.

### 실행과 사용

Windows 11 x64에서 사용할 폴더에 `KeyMeter.exe`를 두고 실행하세요. 배포용 EXE는 Go 설치 없이 실행됩니다. Windows 알림 영역에 민트색 키보드 아이콘이 표시됩니다. 보이지 않으면 숨겨진 아이콘 목록을 확인하세요. 마우스를 올리면 누적값과 상태를 보고, 오른쪽 클릭으로 메뉴를 엽니다.

| 메뉴 | 기능 |
| --- | --- |
| **Settings…** | 오버레이와 로그인 자동 실행을 설정합니다. |
| **Hide overlay / Show overlay** | 표시만 바꾸고 계수는 계속합니다. |
| **Pause counting / Resume counting** | 계수를 정지하거나 재개합니다. 정지 중 입력은 소급해서 더하지 않습니다. |
| **Export backup… / Import backup…** | 누적값과 오버레이 설정을 JSON으로 내보내거나 복원합니다. 복원 전 확인을 받고, 값이 줄어들면 경고합니다. |
| **Exit KeyMeter** | 현재 누적값을 저장하고 종료합니다. |

[설정 화면](#settings)에서 글꼴, 크기, 굵기, 색상, 불투명도, 항상 위, 클릭 통과, 모니터, 모서리와 여백을 바꿀 수 있습니다. **Overlay label (optional)**에는 숫자 위에 표시할 문구를 한 줄, 최대 80자까지 입력할 수 있습니다.

변경은 오버레이에 바로 미리 표시됩니다. **Apply**는 저장하고 창을 유지하고, **OK**는 저장하고 닫습니다. **Cancel**은 마지막 적용값으로 되돌립니다. 로그인 때 자동 실행하려면 **Start KeyMeter when I sign in to Windows**를 켜고 적용하세요. 실행 파일을 옮겼다면 새 위치에서 실행한 뒤 이 설정을 다시 적용하세요.

데이터는 `%LOCALAPPDATA%\KeyMeter`에 저장됩니다. 앱은 주기적으로 누적값을 저장하며 정상 종료 시에도 저장합니다. 갑작스러운 종료 시 마지막 저장 이후의 입력이 유실될 수 있습니다. 가져오기 직전 상태는 `pre-import.json`에 보관합니다. 자동 실행 등록은 현재 Windows 계정에만 적용됩니다.

### 소스에서 빌드

Windows 11 x64에서 Go 1.27 이상을 설치하고 저장소 루트에서 다음 PowerShell 명령을 실행하세요. 테스트와 정적 검사 후 `KeyMeter.exe`를 빌드하고 실행합니다. 같은 경로에 다시 빌드하기 전에 실행 중인 앱을 닫으세요. 빌드만 하려면 [개별 명령](#build-from-source)을 사용하세요.

```powershell
.\build_and_run.ps1
```

### 키 계수 알고리즘

전용 스레드의 Windows 저수준 키보드 훅이 처음 눌린 키만 셉니다. 키를 누른 채 발생하는 자동 반복은 제외하고, 키를 떼면 눌림 상태를 해제합니다. 단축키에서 새로 누른 키는 각각 셉니다. Windows가 주입 입력으로 표시한 이벤트는 계수에서 제외하고, 키 입력은 훅 체인에 전달합니다. 반복 제거에 필요한 눌림 상태만 메모리에 유지하며 키 이름, 입력 내용, 이벤트 이력은 저장하지 않습니다.

훅을 설치할 수 없거나 훅 반응 없이 Raw Input에 새 눌림이 두 번 이상 들어오고 약 400ms가 지나면 Raw Input으로 전환합니다. 훅을 재설치한 뒤 새 눌림이 확인되고 모든 키를 뗀 상태로 잠시 입력이 없으면 훅으로 돌아갑니다. 한 번에 한 경로의 입력만 누적합니다. 전환 경계의 입력은 일부 빠질 수 있고, 여러 키보드에서 같은 키를 겹쳐 누르면 훅의 장치 구분 한계로 덜 셀 수 있습니다.
