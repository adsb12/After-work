# 퇴근 짱구

살짝 옆을 보는 짱구 도트가 투명 배경 위에 서 있고, 생각 말풍선에 퇴근까지 남은 분을 표시하는 Windows 위젯입니다.

## 사용 방법

1. [Releases](../../releases/latest)에서 `AfterWorkShinChan.exe`를 받아 실행합니다.
2. 캐릭터나 말풍선을 마우스 왼쪽 버튼으로 끌어 원하는 위치에 놓습니다. 다른 모니터로 옮길 수 있고, 다시 실행하면 마지막 위치가 복원됩니다.
3. 캐릭터나 말풍선을 우클릭해 퇴근 시간을 설정합니다. 기본값은 오후 6시입니다.
4. 평소에는 짱구가 제자리에서 앉았다 일어납니다. 퇴근 10분 전에는 제자리에서 짧게 뛰고, 퇴근 시간이 되면 말풍선에 인사를 표시합니다. 우클릭 메뉴에서 두 상태를 미리 보거나 애니메이션을 켜고 끌 수 있습니다. 애니메이션을 꺼도 남은 시간과 알림 문구는 갱신됩니다.

## 빌드

Go 1.24 이상에서 Windows 64비트 GUI 실행 파일을 빌드합니다.

```sh
GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build -trimpath -ldflags="-H windowsgui -s -w" -o AfterWorkShinChan.exe main_windows.go
```
