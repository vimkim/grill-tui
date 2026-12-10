<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="./assets/readme/hero-dark.svg">
    <source media="(prefers-color-scheme: light)" srcset="./assets/readme/hero-light.svg">
    <img src="./assets/readme/hero-light.svg" width="100%" alt="grill-tui: 고른 번호 답변만 복사하는 Linux 터미널 Worksheet">
  </picture>
</p>

<p align="center"><a href="./README.md">English</a> · <strong>한국어</strong></p>

grill-tui는 번호가 붙은 질문에 빠르게 답하고, 그 답을 질문한 대화에 다시 붙여 넣는 Linux
터미널 Worksheet입니다. 자주 쓰는 답은 키 하나짜리 Preset으로 입력하고, 여러 줄짜리 Custom
답변을 쓰고, 번호가 맞는 Answer List를 복사합니다.

## How it works

<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="./assets/readme/how-it-works-dark.svg">
    <source media="(prefers-color-scheme: light)" srcset="./assets/readme/how-it-works-light.svg">
    <img src="./assets/readme/how-it-works-light.svg" width="100%" alt="grill-tui 구조: CLI dispatch, Worksheet TUI, SQLite Worksheet Database, 읽기 전용 하위 명령, 클립보드 백엔드">
  </picture>
</p>

`grill-tui`는 `config.toml`에서 키맵을 읽고, 이름별 `flock`을 잡고, Worksheet Database를
불러온 뒤 Bubble Tea Worksheet를 띄웁니다. 답을 고칠 때마다 화면을 갱신하기 전에
`.grill-data/<name>/worksheet.sqlite`에 저장합니다. Choose Mode에서 복사 키를 누르면 고른
답만 번호 붙은 Answer List로 만들어, 동작하는 첫 번째 클립보드 백엔드로 보냅니다. `list`,
`result`, `query` 하위 명령은 같은 데이터베이스를 읽기 전용으로 열기 때문에 TUI가 열려 있어도
쓸 수 있습니다.

## Quickstart

```sh
go install github.com/vimkim/grill-tui/cmd/grill-tui@latest
grill-tui --name planning 12
```

Go는 `GOBIN`이 설정되어 있으면 그곳에, 아니면 `GOPATH/bin`에 설치합니다. 그 디렉터리를
`PATH`에 추가하세요. 태그 릴리스는 이 문서가 설명하는 흐름보다 늦을 수 있습니다. 현재
소스를 써 보려면 다음을 실행합니다.

```sh
git clone https://github.com/vimkim/grill-tui
cd grill-tui
just install
```

`just install`은 설치 위치를 출력합니다. 클론한 디렉터리에서 `just --choose`를 실행하면 다른
레시피를 메뉴에서 고를 수 있습니다.

## What it looks like

![80×24 크기의 실제 Responsive Ledger](docs/images/worksheet-80x24.png)

![120×36 크기의 실제 Insert Mode](docs/images/insert-120x36.png)

두 스크린샷은 실제 프로덕션 바이너리의 PTY 터미널 셀을 캡처한 것입니다. 색 팔레트, 글꼴,
제목 줄은 별도 렌더러가 정합니다. 정지 이미지라서 실제 커서 깜빡임은 확인할 수 없습니다.
[원본 ANSI, 텍스트, 출처 정보](docs/images/README.md)에 소스 바이너리와 터미널 크기가 남아
있습니다. 버려도 되는 프로토타입은 설계 근거로만 씁니다.

## Usage

Worksheet를 둘 디렉터리에서 실행합니다.

```sh
grill-tui                         # implicit Worksheet Name: untitled
grill-tui 12                      # select Answer Slot 12 without a prompt
grill-tui --name planning         # independent named Worksheet
grill-tui --name planning 12      # name and positional START compose
```

새 Worksheet는 양의 시작 번호를 묻고, Answer Slot 열 개로 시작합니다. 기존 Worksheet는
Last Answered Number를 보여 주고 어디서 이어 갈지 묻습니다. Enter를 누르면 그 번호에 1을
더한 슬롯을, 답이 하나도 없으면 첫 슬롯을 고릅니다. Last Answered Number는 중간에 빈 칸이
있더라도 현재 비어 있지 않은 답 중 가장 큰 번호입니다. 가장 최근에 고친 슬롯이 아닙니다.
위치 인자 `START`를 주면 프롬프트 없이 그 번호를 고릅니다. 논리 범위 밖의 번호를 고르면
기존 답을 지우지 않고 범위를 넓힙니다. 마지막 슬롯에서 답하거나 비우고 넘어가면 슬롯이
하나 더 생깁니다. 넓은 빈 범위는 희소하게 저장합니다.

Worksheet Name은 `[a-z0-9][a-z0-9_-]{0,63}` 패턴을 따릅니다. 길이는 1자에서 64자이고,
소문자나 숫자로 시작하며 그 뒤에는 소문자, 숫자, `_`, `-`만 올 수 있습니다. 잘못된 이름은
정규화하거나 저장소에 접근하지 않고 바로 거부합니다. `untitled`는 예약된 이름입니다.
`--name`을 생략하면 이 Worksheet를 고르고, `--name untitled`를 직접 쓰면 거부합니다.

하위 명령을 먼저 씁니다. 기본 Worksheet를 쓰려면 `--name`을 생략합니다.

```sh
grill-tui list
grill-tui result --name planning                 # absolute SQLite path
grill-tui result --name planning --answers       # complete Answer List
grill-tui query 12 20 --name planning             # answered slots 12 to 20 inclusive
grill-tui query --name planning 12 20             # either flag position works
grill-tui config defaults
grill-tui config install                         # refuses to overwrite configuration
grill-tui config install --force                 # backs up the old file before replacement
grill-tui help
grill-tui version
```

`list`는 `NAME`, `RANGE`, `ANSWERED`, `LAST`, `UPDATED`를 최근에 갱신한 순서로 출력합니다.
갱신 시각이 같으면 이름순이고, `untitled`도 포함합니다. 빈 Worksheet의 `LAST`는 `—`입니다.
보관본은 목록에서 뺍니다. 활성 Worksheet 중 하나라도 읽지 못하면 불완전한 목록을 보여 주는
대신 읽지 못한 Worksheet를 모두 stderr에 적고 0이 아닌 코드로 끝납니다.

`result --answers`와 `query`는 답이 없는 슬롯을 빼고, 번호순으로 정렬하고, 여러 줄 답의
이어지는 줄을 답 텍스트 아래로 들여 씁니다. 출력에는 저장된 답과 번호만 들어갑니다. 질문
텍스트는 저장하지도 지어내지도 않습니다. 결과가 비면 stdout도 비고 명령은 성공합니다. 범위
밖의 query 경계는 범위를 넓히지 않습니다. `list`, `result`, `query`는 읽기 전용입니다.
데이터베이스를 만들거나 고치지 않고, 쓰기 잠금을 잡지 않으며, 저장된 Worksheet 상태를 바꾸지
않습니다.

`help`, `-h`, `--help`는 사용법을 보여 줍니다. 자세한 도움말은 `help launch`, `help list`,
`help result`, `help query`, `help config`나 하위 명령의 `--help`로 봅니다. `version`, `-v`,
`--version`은 태그 바이너리에서 `grill-tui vX.Y.Z`를 출력합니다. 빌드 메타데이터에 Git
리비전이 있으면 `grill-tui devel`과 짧은 리비전을 출력합니다. help와 version은 저장소를 열거나
잠그지 않습니다. 플래그 철자가 틀리면 쓸 만한 제안과 함께 실패합니다. 설정 명령은 Worksheet를
열지 않고 사용자 설정만 다룹니다.

## Keys

Normal Mode 바인딩은 대소문자를 구분합니다. 대문자 `C`, `D`, `E`, `Y`는 명령을 실행합니다.

| Normal Mode 키 | 동작 |
| --- | --- |
| `↑` / `↓`, `k` / `j`, `Ctrl-P` / `Ctrl-N` | Answer Slot 사이를 이동 |
| `←` / `→` | 답은 그대로 두고 모든 슬롯 번호를 −1 / +1만큼 옮김. 끝 번호가 잘못되면 거부 |
| `gg` | 첫 슬롯 선택 |
| `G` | Last Answered Number 선택. 비어 있으면 첫 슬롯 |
| `Space` | 현재 답을 비우고 다음으로 이동. 맨 아래에 빈 슬롯 추가 |
| `r` / `R`, `y`, `n` / `N` | `recommended`, `yes`, `no`로 답하고 다음으로 이동 |
| `1`~`5`, `a`~`e`, `A` / `B` | 그 숫자나 글자 그대로 답하고 다음으로 이동 |
| `x` | `explain further`로 답하고 다음으로 이동 |
| `i` | 현재 Custom 답을 Insert Mode에서 편집 |
| `v` | 일부 답만 복사하는 Choose Mode로 진입 |
| `E` | 현재 답을 외부 편집기로 편집 |
| `O` / `o` | 위 / 아래에 빈 슬롯을 넣고 선택. 뒤쪽 답은 번호와 함께 밀림 |
| `D` | 슬롯을 지우고 뒤쪽 슬롯을 위로 당김. 슬롯이 하나뿐이면 거부 |
| `Backspace` / `Delete` | 슬롯과 선택은 두고 답만 비움 |
| `u` | 마지막 의미 있는 답 편집, 비우기, Preset, 번호 이동, 삽입, 삭제를 되돌림 |
| `s`, `Ctrl-S`, `C`, `Y` | 복사하지 않고 Choose Mode로 진입 |
| `PgUp` / `PgDn` | 선택한 답 미리보기 스크롤 |
| 2초 안에 `Ctrl-R` 두 번 | 선택한 Worksheet를 보관하고 초기화 |
| `?` | 실제 바인딩을 묶어서 보여 주는 도움말 열기 |
| `q`, `Ctrl-Q`, `Ctrl-C` | 종료 |
| `Esc` | 아무것도 하지 않음 |

이미 빈 답을 비우는 등 아무것도 바꾸지 않는 동작은 직전의 한 단계 undo를 그대로 둡니다.
슬롯을 지우면 당겨 올라온 슬롯이나 새 맨 아래 슬롯을 선택합니다. ledger 행을 클릭하면 그
행을 선택합니다. ledger 위에서 휠을 굴리면 세 슬롯씩 움직이고 범위 경계에서 멈춥니다.
이미 경계에 있으면 휠은 아무것도 하지 않습니다. 미리보기 위에서 휠을 굴리면 선택은 그대로
두고 줄바꿈된 내용만 스크롤합니다.

## Custom answers

`i`를 누르면 선택한 답을 Bubbles v2 여러 줄 textarea에서 엽니다.

| Insert Mode 키 | 동작 |
| --- | --- |
| `Enter` | 저장하고 다음으로 이동. 필요하면 범위를 넓힘 |
| `Esc` | 저장하고 그 자리에 머문 채 Normal Mode로 복귀 |
| `Ctrl-Q`, `Ctrl-C` | 저장하고 그 자리에 머문 뒤 종료 |
| `Ctrl-J`, `Alt-Enter`, 확장 키보드의 `Ctrl-Enter` | 저장되는 줄바꿈 입력 |

빈 초안으로 편집을 끝내면 답을 비웁니다. 편집 한 번은 Normal Mode undo 한 단계입니다.
초안을 바꾸지 않았으면 직전 undo를 그대로 둡니다. 저장에 실패하면 초안을 지키고 프로세스도
계속 돕니다. 최소 터미널 크기보다 작은 상태에서 저장 후 종료할 때도 같습니다. 직접 친 `q`는
답 텍스트로 들어갑니다. 터미널 크기를 키워 전체 편집기를 되찾거나, 설정한 저장 후 머물기 또는
저장 후 종료 키를 쓰세요.

화살표로 글자와 줄 단위로, Home/End로 줄 끝으로, Ctrl-Home/Ctrl-End로 문서 끝으로,
Ctrl-Left/Ctrl-Right나 Alt-B/Alt-F로 단어 단위로 움직입니다. Backspace/Delete는 커서
앞뒤 글자를 지우고, Ctrl-W는 앞 단어를 지웁니다. 그 밖의 textarea 조작은 도움말에 나옵니다.
화면 폭에 맞춘 줄바꿈은 저장되는 줄바꿈을 만들지 않고, 편집기는 커서가 보이도록 세로로
스크롤합니다. 편집기에는 텍스트 선택, 찾아 바꾸기, 문법 강조, Insert Mode 전용 undo 기록이
없습니다.

**줄바꿈 대체 키로 Ctrl-J를 꼭 지원합니다.** 어떤 터미널은 Ctrl-Enter와 Enter를 구분하지
못합니다. Ctrl-Enter를 따로 받으려면 확장 키보드 보고가 필요합니다. 편집기는 실제로 깜빡이는
터미널 커서를 먼저 쓰고, 터미널 기능을 알 수 없으면 반전 표시 가상 커서를, `TERM=dumb`에서는
깜빡이는 `|` 표시를 씁니다. `NO_COLOR`에서도 이 커서 표시는 남습니다. 실제로 보이는지와
깜빡이는지는 [실제 터미널 점검](docs/release-checklist.md)으로 확인해야 합니다.

터미널의 bracketed paste는 줄바꿈과 명령 글자까지 텍스트 그대로 넣고, Worksheet 동작을
실행하지 않습니다. 붙여 넣기는 터미널의 붙여 넣기 명령으로 하세요. textarea 자체의 클립보드
단축키는 꺼 두었습니다. CRLF로 붙여 넣으면 LF가 되고, 탭은 공백 네 칸으로 바뀌며, 다른 제어
문자는 지웁니다. 손대지 않은 기존 답은 CRLF와 탭까지 원래 바이트를 유지하고, 고친 초안은
정규화된 textarea 텍스트를 씁니다. textarea는 줄바꿈 기준 최대 10,000줄까지 받습니다. 저장된
답, 붙여 넣기, 줄바꿈이 이 한도를 넘으면 텍스트를 바꾸기 전에 거부합니다. 더 긴 답은 `E`로
편집하세요. 이 경우에도 저장된 바이트와 Normal Mode undo는 그대로입니다.

`E`는 `$VISUAL`을 먼저 쓰고, `$VISUAL`이 비었거나 설정되지 않았을 때만 `$EDITOR`를 씁니다.
비어 있지 않은 `$VISUAL`이 잘못된 값이면 `$EDITOR`로 넘어가지 않고 실패를 알립니다. 값은 셸
명령이 아니라 실행 파일 경로 하나입니다. 플래그가 필요하면 래퍼 스크립트를 쓰세요. 편집기는
전체 답이 담긴 개인 임시 파일을 받습니다. 편집기가 성공하고 내용이 바뀌었으면 답을 저장하고
다음으로 이동합니다. 파일이 한 바이트도 바뀌지 않았으면 선택과 직전 undo를 그대로 둡니다.
편집기 오류나 결과 파일을 읽지 못한 경우에는 답, 선택, undo를 지키고 실패를 알립니다.

## Copying your answers

Normal Mode에서 `s`, `Ctrl-S`, `C`, `Y`를 누르면 아무것도 고르지 않은 Choose Mode로 들어가고
클립보드는 건드리지 않습니다. 필요한 답을 고른 뒤 Choose Mode에서 복사 키를 누르면 고른 답만
복사합니다. 어떤 터미널은 흐름 제어용으로 Ctrl-S를 가로챕니다. 이럴 때는 그냥 `s`를 쓰면
됩니다. 고른 답이 없으면 클립보드를 바꾸지 않습니다. 복사한 텍스트는 `result --answers`,
`query`와 같은 번호 붙은 Answer List 형식입니다. 전체 Answer List가 필요하면 `gg`와 `f`로 모든
슬롯을 고르거나 `result --answers`를 실행하세요.

백엔드는 WSL `clip.exe`, Wayland `wl-copy`, X11 `xclip`, `xsel` 순서로 시도하고, 마지막으로
제어 터미널에 OSC 52를 보냅니다. 데스크톱 백엔드는 각 플랫폼의 환경 변수와 실행 파일이 있어야
씁니다. 백엔드 하나가 실패하면 다음 경로로 넘어갑니다. 상태 줄에는 성공한 경로 이름이 나오고,
모든 경로가 실패하면 답은 그대로 둔 채 오류를 알립니다. OSC 52 성공은 시퀀스를 썼다는 뜻일
뿐입니다. 실제 클립보드에 닿으려면 터미널이나 tmux가 클립보드 갱신을 허용해야 합니다.
`TERM=dumb`에서는 이 대체 경로를 쓸 수 없습니다. 실제 데스크톱이나 SSH 클립보드 수신은 릴리스
체크리스트로 확인하세요.

## Choosing answers for reasked questions

`explain further`로 답하면 대화 쪽에서 그 질문을 바꿔 새 질문과 함께 다시 물을 수 있습니다.
Normal Mode나 Insert Mode에서 해당 답을 고친 뒤, Choose Mode로 이번 라운드가 묻는 번호만
복사하세요.

Normal Mode에서 `v`나 복사 키(`s`, `Ctrl-S`, `C`, `Y`)를 누릅니다. 커서는 현재 Answer Slot에
머물고, 고른 항목은 비어 있으며, 진입만으로는 아무것도 복사하지 않습니다. `>`는 커서이고,
`[x]`는 고른 슬롯, `[ ]`는 고르지 않은 슬롯입니다. 헤더에는 Choose Mode와 고른 슬롯 수가
나옵니다. 답이 없는 슬롯을 골랐어도 수에 들어갑니다.

| Choose Mode 키 | 동작 |
| --- | --- |
| `↑` / `↓`, `k` / `j`, `Ctrl-P` / `Ctrl-N` | 고른 항목은 그대로 두고 커서 이동 |
| `gg` / `G` | 첫 슬롯 / Last Answered Number. 비어 있으면 첫 슬롯 |
| `Space` | 현재 슬롯 선택을 토글하고 다음으로 이동. 마지막 논리 슬롯에서는 머묾 |
| `f` | 커서부터 Last Answered Number까지 모두 고르고 그곳으로 이동 |
| `s`, `Ctrl-S`, `C`, `Y` | 고른 슬롯 중 답이 있는 것만 복사. Choose Mode 유지 |
| `PgUp` / `PgDn` | 선택한 답 미리보기 스크롤 |
| `?` | Choose Mode 도움말 열기. 닫아도 고른 항목 유지 |
| `Esc` | 고른 항목을 버리고 Normal Mode로 복귀 |
| `q`, `Ctrl-Q`, `Ctrl-C` | 종료 |

이번 라운드가 **Q3, Q5, Q8부터 Q11까지**를 묻고, Last Answered Number가 Q11이라고 합시다.

1. Normal Mode에서 Q3으로 가서 `v`를 누릅니다.
2. Q3에서 Space를 누르고, Q5로 가서 Space, Q8로 가서 Space를 누릅니다.
   Q3, Q5, Q8이 선택되고 커서는 Q9에 있습니다.
3. `f`를 누릅니다. Q9부터 Q11까지 기존 선택에 더해지고 커서는 Q11로 갑니다.
4. `s`를 누릅니다. 클립보드에는 **3, 5, 8, 9, 10, 11**번 답만 이 순서로, 원래 질문 번호와
   여러 줄 들여쓰기를 유지한 채 들어갑니다.

이미 고른 슬롯에서 Space를 다시 누르면 선택이 풀리고 다음으로 이동합니다. `f`는 기존 선택에
더합니다. 답이 있는 가장 큰 번호에서 멈추고, 뒤쪽 빈 슬롯은 무시합니다. 답이 하나도 없거나
커서가 그 번호보다 뒤에 있으면 앞으로 고를 답 범위가 없다고 알리고 선택은 그대로 둡니다.
중간의 빈 슬롯도 고를 수 있지만, 답이 없는 슬롯은 복사한 Answer List에서 빠집니다. 고른 답에
아직 `explain further`가 남아 있으면 바꾸기 전까지 그대로 복사됩니다.

답이 있는 슬롯을 하나도 고르지 않았으면 복사는 클립보드를 바꾸지 않고 그 결과를 알립니다.
복사에 실패해도 고른 항목과 답은 남습니다. 복사에 성공해도 고른 항목은 남아서 다시 복사하거나
고칠 수 있습니다. 고른 항목과 Choose Mode 탐색은 임시 상태입니다. 도움말을 열거나 터미널
크기를 바꿔도 남지만, 모드를 나가거나 다시 시작하면 사라집니다. Worksheet 데이터를 저장하지
않고 답 undo도 쓰지 않습니다. 마우스 클릭과 휠은 고른 항목을 바꾸지 않고 커서만 움직이며,
미리보기 위의 휠은 답을 스크롤합니다.

답 편집, Preset 입력, 번호 이동, 슬롯 삽입과 삭제, undo, 초기화는 Normal Mode로 돌아가서
하세요. Insert Mode 초안은 Choose Mode에 들어가기 전에 끝내야 합니다. Space는 Normal Mode에서
비우고 넘어가기, Insert Mode에서는 공백 문자 그대로입니다. 답은 사용자가 직접 고르고, 어떤
질문을 다시 물을지는 대화가 정합니다.

## Storage and SQL

Worksheet마다 기준이 되는 SQLite 데이터베이스가 하나씩 있습니다.

```text
.grill-data/<name>/worksheet.sqlite
.grill-data/<name>/worksheet.backup.sqlite
.grill-data/<name>/worksheet.lock
.grill-data/<name>/archive/<timestamp>.sqlite
```

데이터 디렉터리 권한은 소유자 전용 `0700`이고, 데이터베이스, 백업, 잠금 파일, 보관본, 데이터
파일은 `0600`입니다. `.grill-data/.gitignore`가 저장된 답을 Git에서 뺍니다. 답, 번호, 저장된
상호작용과 undo 상태는 SQLite가 갖습니다. JSON 사본이나 따로 생성하는 내보내기용
데이터베이스는 없습니다. 이유는 [아키텍처 결정 기록](docs/adr/0001-sqlite-per-worksheet.md)에
있습니다.

공개 SQL 뷰의 열은 **이 순서 그대로**입니다.

| 뷰 | 열 |
| --- | --- |
| `answer_slots` | `question_number`, `answer`, `is_answered` |
| `answered_questions` | `question_number`, `answer` |
| `worksheet_info` | `worksheet_name`, `first_number`, `last_number`, `last_answered_number`, `answered_count`, `updated_at` |

`answer_slots`는 희소하게 저장한 빈 슬롯까지 모든 논리 슬롯을 담습니다. 답이 없으면 `answer`는
`''`, `is_answered`는 `0`이고, 답이 있으면 `1`입니다. `answered_questions`는 빈 슬롯을
뺍니다. `worksheet_info`는 한 행입니다. `last_answered_number`는 Worksheet가 비었으면
`NULL`, 아니면 답이 있는 가장 큰 번호이고, `updated_at`은 RFC 3339 타임스탬프입니다. SQL 행
순서는 `ORDER BY` 없이는 보장하지 않습니다. 비공개 테이블은 호환성을 약속하는 인터페이스가
아닙니다.

SQLite CLI를 설치했다면 다음처럼 조회할 수 있습니다.

```sh
db="$(grill-tui result --name planning)"
sqlite3 -readonly "$db" 'SELECT question_number, answer, is_answered FROM answer_slots ORDER BY question_number;'
sqlite3 -readonly "$db" 'SELECT question_number, answer FROM answered_questions WHERE question_number BETWEEN 12 AND 20 ORDER BY question_number;'
sqlite3 -readonly "$db" 'SELECT worksheet_name, first_number, last_number, last_answered_number, answered_count, updated_at FROM worksheet_info;'
```

Worksheet Name이 다르면 TUI 쓰기 프로세스를 동시에 여러 개 띄울 수 있습니다. 이름별
애플리케이션 `flock`이 같은 Worksheet의 두 번째 쓰기 프로세스를 분명한 메시지와 함께
거부합니다. SQLite 트랜잭션과 WAL 덕분에 TUI가 열려 있는 동안에도 읽기 전용 CLI와 외부
SQLite 리더가 커밋된 답을 볼 수 있습니다. 외부 클라이언트는 `-readonly`로 여세요. 외부 쓰기는
지원하지 않습니다. 애플리케이션 잠금, undo, 권한, 백업 보장을 모두 건너뛰기 때문입니다.

애플리케이션은 일관된 SQLite 백업을 만들고, 믿고 쓰기 전에 검증합니다. 대화형으로 열 때 기본
파일이 없거나 깨졌으면 유효한 백업에서 복구하고, 그 전에 깨진 기본 파일을
`worksheet.corrupt-*.sqlite`로 보존합니다. 둘 다 쓸 수 없으면 빈 Worksheet를 만드는 대신
복구 안내와 함께 멈춥니다. 지원하지 않는 스키마는 거부하고, 예전 `.grill-tui` 상태는
무시합니다. 예전 데이터 가져오기나 스키마 마이그레이션은 없습니다.

`Ctrl-R`을 한 번 누르면 초기화가 준비 상태가 되고, 다른 키를 누르거나 시간이 지나면
취소됩니다. 2초 안에 한 번 더 누르면 타임스탬프가 붙은 유효한 보관본을 쓰고, 활성 기본 파일과
백업을 지운 뒤, 같은 Worksheet Name의 시작 번호 프롬프트로 돌아갑니다. 이전 보관본은 계속
남습니다. Worksheet를 열거나 이어 가는 것만으로는 답을 초기화하거나 바꾸거나 보관하지 않습니다.

## Responsive layout

Responsive Ledger는 맨 위에 제품, 모드, 이름, 범위, 진행 상황을 담은 짧은 헤더를 두고, 그
아래에 ledger, 크기가 제한된 미리보기나 편집기, 별도 상태 줄, 모드별 동작 줄을 놓습니다.
80×24에서 Normal Mode는 ledger 열 줄과 작은 미리보기를 보여 주고, Insert Mode는 편집기에 더
많은 높이를 줍니다. 화면이 높을수록 슬롯이 더 많이 보입니다. 내용은 가운데 정렬하고 폭은
112열로 제한합니다. 지원하는 최소 크기는 50×15이고, 그보다 작으면 이를 알리는 안내가 나옵니다.
폭이 좁으면 긴 이름, 헤더 정보, 상태 메시지가 짧게 잘릴 수 있습니다.

미리보기는 크기가 제한됩니다. PgUp/PgDn과 미리보기 패널의 휠로 숨은 줄을 볼 수 있습니다.
크기 변경, 미리보기 스크롤, 도움말 스크롤은 보이는 배치만 바꿉니다. Worksheet 상태를 저장하지
않고, 답, 선택, Insert 초안, undo도 잃지 않습니다. 색은 선택, 빈 슬롯, 모드, 경고, 오류를
나타내는 텍스트 표시를 한 번 더 보여 줄 뿐입니다. 색을 끄려면 `NO_COLOR=1`을 설정하세요.
공백만 있는 Custom 답은 `(answered, blank)` 표시가 붙어서 답이 없는 슬롯과 구분됩니다.

## Customizing keys

`config defaults`는 전체 TOML을 출력합니다. `config install`은
`$XDG_CONFIG_HOME/grill-tui/config.toml`(보통 `~/.config/grill-tui/config.toml`)에 파일을
쓰고, 이미 있으면 덮어쓰지 않습니다. `--force`를 주면 타임스탬프 붙은 백업을 먼저 만듭니다.
알 수 없는 동작, 잘못된 키, 틀린 값 타입, 같은 모드 안의 중복 바인딩과 모호한 접두어는
Worksheet를 열기 전에 거부합니다.

바인딩은 배열이고 모드별로 나뉩니다. Normal Mode는 `[keymap]`, Insert Mode는
`[keymap.insert]`, Choose Mode는 `[keymap.choose]`, 시작과 재개 프롬프트는
`[keymap.prompt]`, 도움말 화면은 `[keymap.help_view]`입니다. Normal Mode의 `copy`와
`choose_mode`는 둘 다 복사 없이 Choose Mode로 들어가고, `[keymap.choose].copy`가 고른 답을
복사합니다. Normal Mode의 다른 동작에 `v`를 쓰려면 기본 `choose_mode` 바인딩 `v`를 다른 키로
바꾸거나 `choose_mode = []`로 꺼야 합니다. 바인딩 하나는 단일 키(`"z"`), 이어 치는
시퀀스(`"gg"`), 이름 붙은 키 시퀀스(`"ctrl+x ctrl+y"`) 중 하나입니다. 시퀀스는 대소문자를
구분합니다. 입력 중인 접두어는 상태 줄에 나오고, 기본값으로 1초 뒤 만료되며, 맞지 않는 키가
오면 취소됩니다. 그 맞지 않는 키는 원래 동작을 그대로 실행합니다. 터미널이 키를 한꺼번에
보내든 하나씩 보내든 똑같이 동작합니다.

다음 예시는 이동 키를 바꾸고, Ctrl-C는 저장 후 종료로 두면서 Ctrl-Q를 저장 후 머물기로
바꿉니다.

```toml
[input]
sequence_timeout_ms = 1000 # allowed: 100 to 5000 milliseconds

[keymap]
choose_mode = ["ctrl+v"] # release v for the movement binding below
move_down = ["z", "v"]
quit = ["q"]
preview_up = ["pgup"]
preview_down = ["pgdown"]

[keymap.insert]
commit = ["enter"]
finish = ["esc", "ctrl+q"]
save_quit = ["ctrl+c"] # remove Ctrl-Q here to avoid a same-mode conflict
newline = ["ctrl+enter", "ctrl+j", "alt+enter"]

[keymap.choose]
toggle = ["space"]
forward = ["f"]
close = ["esc"]
move_down = ["down", "j", "ctrl+n"]
move_up = ["up", "k", "ctrl+p"]
jump_first = ["gg"]
jump_last = ["G"]
copy = ["s", "ctrl+s", "C", "Y"]
preview_up = ["pgup"]
preview_down = ["pgdown"]
help = ["?"]
quit = ["q", "ctrl+q", "ctrl+c"]

[keymap.help_view]
up = ["up", "k"]
down = ["down", "j"]
page_up = ["pgup"]
page_down = ["pgdown", "space"]
first = ["home"]
last = ["end"]
close = ["?", "esc"]
quit = ["q", "ctrl+q", "ctrl+c"]
```

도움말은 Navigation, Answering, Editing, Structure, Output, Worksheet로 묶여 있고, 실제
바인딩을 보여 주며(바인딩이 없으면 `[]`), 작은 화면에서는 페이지로 넘깁니다. 위의 도움말 조작
키가 기본값이고, 도움말을 닫아도 Worksheet 상태와 undo는 그대로입니다. Normal `quit`, Insert
`commit`, `finish`, `save_quit`, 프롬프트 `submit`과 `quit`, 도움말 `close`와 `quit`에는 각각
바인딩이 하나 이상 남아 있어야 합니다. Choose Mode의 `close`, `quit`, `copy`도 마찬가지입니다.
Normal Mode와 Choose Mode의 `copy`에는 Ctrl-S 말고 다른 키가 하나 이상 있어야 합니다. Choose
Mode 바인딩은 따로 관리하므로 Normal Mode의 이동이나 복사 키를 바꿔도 Choose Mode는 바뀌지
않습니다. 모드가 나뉘어 있어서 같은 키가 Normal, Insert, Choose, 프롬프트, 도움말에서 서로
다른 일을 할 수 있습니다. Choose Mode 도움말은 바인딩이 없는 동작까지 포함해 실제 바인딩을
보여 줍니다.

## V1 platform boundary

V1은 Linux 터미널을 지원합니다. Windows Terminal 안의 WSL Linux, Wayland, X11, SSH, tmux도
포함합니다. Windows와 macOS 네이티브 실행, AI 서비스 연동, 스키마나 예전 데이터 마이그레이션,
`go install` 외의 패키징은 이번 릴리스 범위가 아닙니다. 실제 터미널 관찰 결과와 남은 수동
점검은 [릴리스 체크리스트](docs/release-checklist.md)에 있습니다. 프로토타입 코드와 배치 전환
컨트롤은 프로덕션에 들어가지 않습니다.

## Development

이 프로젝트는 [just](https://github.com/casey/just)를 씁니다. `just`를 실행하면 레시피 목록이
나오고, `just --choose`로 메뉴에서 하나를 고를 수 있습니다.

```sh
just run --name planning 12
just check           # formatting, vet, complete acceptance suite
just check-uncached  # check without the Go test cache
just test -run TestInstalledWorksheetWorkflow -count=1 -timeout=90s
just test-race       # full suite under the race detector
just build           # build into .tmp/
just install         # install current source and print its destination
just smoke-install   # isolated install, named PTY workflow, CLI and public SQL
```

인수 테스트는 새로 컴파일한 실행 파일을 하위 프로세스와 PTY로 구동합니다. 설치 smoke
테스트도 같은 테스트 코드를 쓰되, 테스트 전용 외부 실행 파일 선택자를 씁니다. `just install`로
임시 `GOBIN`에 설치하고 `just test`로 이름 붙은 Worksheet 흐름을 실행합니다. 작업 디렉터리와
설정 디렉터리를 격리하고, 저장된 여러 줄 답, 재개, 동시 리더,
list/result/query/config/help/version, Choose Mode 선택 복사 결과, 공개 SQL을 확인합니다.
프로덕션 CLI에는 테스트 전용 경로가 없습니다. 푸시하기 전에 `just check`를 실행하세요. GitHub
Actions도 같은 저장소 검사를 실행합니다.

문서 자산은 레시피 두 개로 다시 만듭니다.

```sh
just screenshots      # recapture docs/images from the production binary
just readme-diagrams  # re-export assets/readme/how-it-works-*.svg with Archify
```

`just screenshots`에는 Python 3와 DejaVu Sans Mono가 필요합니다. 자세한 내용은
[프로덕션 터미널 캡처](docs/images/README.md)를 보세요. `just readme-diagrams`는
`assets/readme/source/how-it-works.json`을 렌더링하며 Node.js, Chromium, Archify 스킬이
필요합니다. `ARCHIFY`에 스킬 디렉터리를 지정하세요. `assets/readme/`의 히어로 배너는 손으로
쓴 SVG입니다.

## License

[MIT 라이선스](LICENSE)로 배포합니다.
