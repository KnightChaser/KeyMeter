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

첫 구현은 기본 우측 하단 오버레이, 키 누름 계수와 중복 제거, 누적값 저장과 복원을 지원합니다. 종료할 때는 실행한 Windows 세션에서 `Start-Process .\KeyMeter.exe -ArgumentList '--quit' -Wait`를 사용합니다. 트레이, 설정 창, 자동 실행은 후속 구현 범위입니다.

상태는 `%LOCALAPPDATA%\KeyMeter\state.json`에 저장됩니다. 변경된 카운트는 약 1초마다 쓰고 정상 종료 시 마지막 값도 저장합니다. 강제 종료나 전원 차단 시 마지막 저장 이후 입력이 유실될 수 있습니다. JSON을 외부 도구에서 편집하면 큰 정수의 정밀도가 손실될 수 있습니다.

## Raw Input 진단

실행 중인 KeyMeter를 종료한 뒤 저장소 루트에서 실행합니다.

```powershell
.\build_and_run.ps1 -Diagnostics
```

이미 빌드했다면 `Start-Process .\KeyMeter.exe -ArgumentList '--diagnostics'`로 실행할 수 있습니다.

오버레이에 `Raw 0 | Counted 0`이 표시됩니다. `Raw`는 정상적으로 읽은 키보드 Raw Input 눌림 이벤트 수로, 자동 반복이나 계수 전에 걸러진 이벤트도 포함합니다. `Counted`는 실제 누적값의 증가량입니다. 키를 떼는 이벤트는 두 값에 포함되지 않습니다. 두 수치는 이번 실행에서만 표시되고 저장되지 않습니다. 평소 누적값은 진단 중에도 갱신됩니다.

Win+R, Win+T, Ctrl+Esc를 테스트할 때는 모든 키를 뗀 상태에서 각 단축키 직전과 직후 값을 비교합니다. 창을 닫기 위해 Esc를 누르기 전에 직후 값을 확인합니다. `Raw +1 / Counted +1`은 진단 지점까지 눌림 이벤트 하나가 도달했다는 뜻입니다. `Raw +2 / Counted +1`은 두 이벤트 중 하나가 계수 조건을 통과하지 않았다는 뜻입니다.

## Windows 검증

Windows 11 Home 25H2 x64에서 기본 오버레이 창이 표시되고, 테스트용 상태 파일의 누적값으로 다시 실행하면 오른쪽 아래 위치를 유지한 채 왼쪽으로 폭이 커지는 것을 확인했습니다. 계수 중복 제거, 장치 식별, 최대값, 파일 잠금, 재시작과 백업 복구는 Go 테스트로 검증했습니다.

실물 키보드 검증은 별도로 수행합니다. 오버레이를 실행하고 메모장을 활성화한 뒤 문자 키를 한 번 누르고 길게 누르는 동작을 각각 확인합니다. 각 동작에서 카운트가 1씩 증가하고 포커스가 메모장에 유지되어야 합니다. 종료 명령을 실행하고 다시 시작해 누적값을 확인합니다. 여러 키보드 및 절전·잠금 경계는 [인수 테스트 표](REQUIREMENTS.md)를 따릅니다.
