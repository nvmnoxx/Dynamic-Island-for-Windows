# Dynamic Island for Windows: notatki dla Claude

Widget w stylu Dynamic Island dla Windows 11: muzyka, powiadomienia z szybkimi odpowiedziami (także dokładne odpowiedzi na Discordzie i połączenia z Discorda), minutnik, stoper, alarmy, woda, lista zadań, pogoda. Jeden przenośny `Dynamic Island.exe`, czysty Go bez zewnętrznych bibliotek. Opis dla użytkowników jest w `README.md`.

## Jak pracować z autorem

- Rozmawiaj po polsku, zwięźle i konkretnie. Autor podpisuje się jako **noxxy**.
- Autor sam testuje `.exe` na swoim Windows 11. W chmurze nie da się go uruchomić (nie ma Windows ani Wine), więc mów to wprost i nigdy nie pisz, że coś sprawdzono na Windows.
- Po każdej zmianie: gofmt, vet, testy, podgląd PNG zmienionych widoków (obejrzyj je), build `.exe`. Na końcu krótko napisz, co się zmieniło i jak tego używać.
- Instrukcja aktualizacji dla autora: prawy przycisk na wyspie → „Zamknij Dynamic Island”, podmień `Dynamic Island.exe`, uruchom ponownie. Ustawienia zostają.
- Pliki `.exe` nie trafiają do repozytorium (`.gitignore`). Gotowy program idzie do GitHub Releases.

## Zasady, których nie wolno złamać

- **Prywatność autora:** nigdzie nie wpisuj jego prawdziwego imienia ani nazwiska: kod, komentarze, testy i dane testowe, README, zrzuty, opisy wydań, wiadomości commitów, nazwy gałęzi. W testach używaj neutralnych nazw (np. `tester`, `Ola`, `Kuba`). Autor to wyłącznie **noxxy** (`appAuthor`), stopka w ustawieniach: `Dynamic Island <wersja> · Created by noxxy`.
- **Autorstwo w README:** sekcja *Author* mówi, że autorem jest noxxy, a program powstał z pomocą Claude. Ma zostać.
- **Nowe wersje i wydania:** zawsze według sekcji *Nowa wersja* niżej: nazwy gałęzi, commitów, pull requestów, tagów i wydań mają być spójne z poprzednimi wersjami.
- **Nazwa repozytorium** `nvmnoxx/Dynamic-Island-for-Windows` jest wpisana w aktualizator (`updRepo`), który przyjmuje tylko pliki spod tego adresu. Zmiana nazwy repo odcina zainstalowane kopie od aktualizacji.
- **Discord:** odpowiedź nigdy nie może trafić w losowe miejsce. Wysyłaj sama tylko z dowodem, że okno to właściwy kanał: zgodny kanał z RPC albo świeże kliknięcie powiadomienia z potwierdzoną zmianą tytułu okna. Bez dowodu: na serwerze odmów od razu, w prywatnej rozmowie tylko wklej tekst, a Enter naciska użytkownik. Nie używaj ponownie starych elementów UIA powiadomień. Nigdy nie proś o Client Secret. Jest przechowywany zaszyfrowany (DPAPI) w `discord.dat`.
- **Bez zewnętrznych bibliotek:** tylko biblioteka standardowa Go, COM/WinRT przez `syscall.SyscallN`, własny renderer i parser TTF.
- **Teksty:** w kodzie po angielsku w `tr("…")`, polskie tłumaczenie w mapie `pl` w `lang.go`. `TestTranslations` wymaga wpisu dla każdego `tr`.
- **Kolory:** tylko globale ustawiane w `look.apply()` (`orange` = akcent, `white`, `gray`, `soft`, `bgCol` itd.). Pierwszy akcent (`FF9F0A`) zachowuje domyślny wielokolorowy wygląd, każdy inny koloruje wszystko (`TestAccentEverywhere`).
- **Klikalne elementy** zawsze przez `is.zone(...)`, wtedy kursor zmienia się w łapkę (`TestHandCursor`).
- **Logi** nie mogą zawierać treści wiadomości (używaj `shape()`).
- **Nazwa** „Dynamic Island” to znak towarowy Apple. Autor na razie ją zostawia, ale planuje zmianę. Zastrzeżenie „Not affiliated with Apple” w README musi zostać. Przy zmianie nazwy przenieś ustawienia ze starego folderu `%APPDATA%\Dynamic Island`.
- Komentarze w kodzie piszemy po polsku.

## Nowa wersja (przykład: 1.3)

Autor robi każdą wersję na osobnej gałęzi i scala ją do `main` przez pull request. Nazwy mają wyglądać tak samo jak przy 1.1 i 1.2:

1. **Gałąź:** `Dynamic-Island-1.3`, utworzona od aktualnego `main` (w nazwie gałęzi myślniki zamiast spacji). Pracuj i wysyłaj zmiany tylko tam. Jeśli sesja ma przydzieloną gałąź `claude/...`, a autor nie podał gałęzi wersji, zapytaj go, zanim zaczniesz.
2. **Commity:** tytuł każdego commita to dokładnie `Dynamic Island 1.3`, a co się zmieniło, opisz w treści commita pod tytułem. GitHub pokazuje przy plikach tylko tytuł. Drobne poprawki na `main` między wersjami: tytuł z aktualną wersją, np. `Dynamic Island 1.2`. Pod opisem zostaw `Co-Authored-By: Claude …`, ale nie dodawaj linku `Claude-Session` ani w commitach, ani w opisach pull requestów: autor nie chce go w historii.
3. **Numery wersji:** `appVersion = "1.3"` w `island.go`; w `wyspa.rc` `FILEVERSION` i `PRODUCTVERSION` `1,3,0,0` oraz `"1.3"` w `FileVersion` i `ProductVersion`; w `wyspa.manifest` `version="1.3.0.0"`. Potem przebuduj `rsrc_windows_amd64.syso` (polecenie niżej). Stopka w ustawieniach bierze wersję z `appVersion`.
4. **README i zrzuty:** dopisz nowe funkcje do README, a zrzuty w `docs/` odśwież, jeśli zmienił się wygląd (`PREVIEW_FLAT=1`). Sekcja *Author* i zastrzeżenie „Not affiliated with Apple” zostają. Nowości wpisz też do `whatsNew` w `welcome.go` (ekran powitalny pokazuje je przy pierwszym uruchomieniu nowej wersji), z tłumaczeniem w `lang.go`.
5. **Pull request** do `main` z tytułem `Dynamic Island 1.3` i listą zmian w opisie. Scala autor: „Create a merge commit” z tytułem `Dynamic Island 1.3`.
6. **Tag** `v1.3` dopiero na commicie scalającym w `main`. Reguła na GitHubie blokuje przestawianie i usuwanie tagów `v*`, więc tag musi od razu trafić we właściwy commit.
7. **Wydanie:** tytuł `Dynamic Island 1.3`, opis w stylu poprzednich: zdanie o najważniejszej nowości, lista zmian, „Updating from 1.2: click Update on the island or in Settings → Updates. Your settings stay.”, „Download Dynamic Island.exe below and run it. Requires Windows 11, 64-bit.” i „Not affiliated with Apple.”. Dołącz `Dynamic Island.exe` zbudowany z tagu `v1.3`, zawsze pod tą nazwą, bez numeru wersji: README odsyła do tej nazwy, a autostart Windows zapisuje pełną ścieżkę do pliku. Przed wgraniem sprawdź, że plik to nowa wersja (inny SHA-256 niż poprzednie wydanie, nowe teksty w środku): wydanie ze starym `.exe` sprawia, że aktualizator w kółko proponuje tę samą wersję. Jeśli nie możesz sam utworzyć tagu albo wydania, przygotuj autorowi `.exe` i gotowy opis do wklejenia.
8. Po scaleniu gałąź `Dynamic-Island-1.3` można usunąć.

## Polecenia

```sh
gofmt -w *.go
GOOS=windows go vet . && go vet . && go test .     # testy działają tylko poza Windows (tag !windows)
go run . /tmp/prev            # każdy widok jako PNG (skala 1.5)
go run . /tmp/prev 1.5 pl     # po polsku, zegar z sekundami
PREVIEW_FLAT=1 go run . /tmp/prev   # jednolite tło, do zrzutów w docs/
PREVIEW_DESK=708x394 go run . /tmp/prev   # tło o stałym rozmiarze w pikselach („ekran” na docs/notch.png)
GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build -trimpath -ldflags "-s -w -H windowsgui" -o "Dynamic Island.exe" .
llvm-rc /FO wyspa.res wyspa.rc && llvm-cvtres /MACHINE:X64 /OUT:rsrc_windows_amd64.syso wyspa.res   # po zmianie wyspa.rc, wyspa.manifest lub ikony
```

Nowe widoki dodawaj też jako scenę podglądu w `preview_other.go` (mapa nazw scen → funkcja; osobne okna w mapie `wins`, sceny `s*_set…` i `w*_welcome`).

## Budowa

Model i widoki nie zależą od platformy (`island`). Interfejs `platform` ma dwie implementacje: `app` (Windows, `*_windows.go`) i `nop` (podgląd i testy, `preview_other.go`). Widoki są w trybie natychmiastowym: `is.zone(x, y, w, h, id, arg)` zwraca najechanie, kliknięcia obsługuje `is.click(id, arg)`, przeciąganie `press/drag/release`, kółko `wheel`. Animacje to sprężyny `spring{v, vel, to}` krokowane w `tick` i wpisane w `wait()`.

- `island.go`: model, `tick`, kliknięcia, kółko, odpowiedzi, wyciszanie, parowanie z Discordem, głośność (polecenia numerowane `volSeq`/`volPend`, odczyt z systemu zawsze wygrywa)
- `views.go`: strony i ich wysokości (`pageH` = treść razem z dawnym dolnym paskiem 50 px; `fullH` = cała rozwinięta strona), rysowanie wyspy z rozmytym tłem. Każda strona: na górze pasek `hdr()`/`head()` (bateria, data, godzina, `drawHeader`; odstęp zegara od krawędzi równy odstępowi od treści, w stylu Notch mniejszy; bez zegara i baterii znika), treść przesunięta o `bodyY(p)` (treść każdej strony zaczyna się 20 pod paskiem, `pageTop`), na dole (Ustawienia → Wygląd → Nawigacja, `Look.Nav`, wysokość dołu `navBottom`): ikony stron `navIcons` (`drawNavIcons`, domyślnie), kreska z kropkami `navH` (`drawNav`, zawsze widoczne) albo nic (`navNone`, margines `navPad`; strony zmienia wtedy tylko Ctrl + kółko). Dawne `Look.Dots` z 1.3 przechodzi w `look.fix()` na kropki. Pod wyborem podpowiedź o Ctrl + kółko. Strzałek i przeciągania boków już nie ma (autor je wycofał). Strony zmienia tylko Ctrl + kółko (`wheelCtrl`, `MK_CONTROL` z `WM_MOUSEWHEEL`), gdziekolwiek na rozwiniętej wyspie; samo kółko działa tylko na elementach z własnym kółkiem (`wheelPage`: `tlarea`/`seek`/`vol` głośność, `truler`/`tedit` minutnik, przewijane listy, `laps`, suwaki, godzina alarmu). Treść stron jest przycinana nad paskiem stron (`canvas.clipEnd` w `drawPage`), żeby w trakcie animacji pasek nie wchodził na przyciski. Strefy bez kliknięcia: `passive()`. Tło w kolorze okładki (`drawArtGlow`, `artGlow`) jest jedno dla całej wyspy, rysowane w `draw()` pod widokami na bieżącą wielkość wyspy (bez czarnych pasów przy zwijaniu i przejściach); ile go widać, mówi sprężyna `artA` (`glowTarget`: strona muzyki z napisami albo mała wyspa z linijką)
- Zmiana strony: treść przesuwa się w bok w kolejności ikon (`slide` x100, `tickSlide`, `drawBodies`/`drawBody`; strony pośrednie przelatują), pasek na górze i ikony stoją w miejscu. Kółko zmienia stronę od razu przy każdym zdarzeniu, animacja nadąża
- `bass.go`: filtr pasmowy 125 Hz i obwiednia (`bassMeter`) do pulsowania gradientu przy napisach (`is.bass`, `drawArtGlow`); `bass_windows.go`: WASAPI loopback (`IAudioClient`, `IAudioCaptureClient`) tylko gdy widać tło okładki (strona muzyki lub mała wyspa z napisami, `artA.to > 0`) i gra muzyka (`bassWant`), nic nie jest zapisywane ani wysyłane
- `lyrics.go`: napisy do muzyki z LRCLIB (`lyricsClient`: `/api/search`, wybór wyniku po długości utworu ±3 s, parser LRC), kolumna `lyrW` po prawej stronie muzyki; strona muzyki z napisami ma szerokość `pageW+lyrW` (`pageWidth`, `pageSpan` rośnie razem z wyspą). Pytamy tylko przy włączonych napisach, wysyłamy tytuł, wykonawcę i długość; tytuł nie trafia do dziennika. Przy napisach mała wyspa (`vCompact`, `actMedia`) jest cały czas widoczna i pokazuje bieżącą linijkę z gradientem okładki (`lyricNow`, `mediaActive`, `pick`); przed pierwszą linijką i bez tekstu z czasami wygląda jak zwykle. `lyrics_windows.go`: zapytanie w tle
- `look.go`: wygląd, suwaki, zakładki ustawień, stopka z autorem, styl Wyspa/Notch (`Look.Notch`, wklęsłe „uszy” `notchEar`). Wielkość „100%” to naprawdę 105% (`sizeBoost` w `zoomFor`), suwak pokazuje 100%
- `tabs.go`: zakładka Ogólne (język, zegar `NoClock`, sekundy), kolejność i widoczność zakładek, alarmy
- `ruler.go`: minutnik na podziałce (kółko, przeciąganie, limit `maxTimer` = 2:00:00)
- `laps.go`: przewijany pasek flag stopera; `marquee.go`: przewijanie długiego tytułu utworu (tylko na rozwiniętej karcie)
- `blur.go`, `blur_windows.go`: rozmyte tło (zrzut ekranu spod wyspy, okno wyłączone z przechwytywania przez `WDA_EXCLUDEFROMCAPTURE`; gdy system odmówi, `noBlur`)
- `update.go`: aktualizacje z GitHub Releases (najnowsze wydanie, pobranie do `%TEMP%`, kontrola rozmiaru i SHA-256, podmiana pliku `swapExe` z ponawianiem, zakładka Ustawienia → Aktualizacje). Podmiana: działający `.exe` przemianowany na `.old`, nowy zapisany od zera pod nazwą programu z bajtów sprawdzonych skrótem. `update_windows.go`: sprawdzanie i pobieranie w tle, ponowne uruchomienie; folder bez prawa zapisu (np. Program Files): ten sam program uruchomiony przez UAC z `/install <plik> <sha256>` podmienia tylko własny plik. Zgoda administratora tylko po kliknięciu, nigdy w tle
- `todo.go` (lista zadań, odhaczone znikają następnego dnia `todoNewDay`), `water.go` (szklanki, przypomnienia 8–22 co `Every` minut aż do celu, domyślnie wyłączone, baner `Kind: "water"`), `weather.go` (Open-Meteo: wyszukiwanie miasta `findCity`, prognoza tylko przy otwartej stronie pogody, co 15 min; nad wykresem przełącznik Godziny/Dni `Weather.Days`, `wxview`: 10 godzin albo 7 dni `weatherDays`, daty dni w strefie czasowej miasta z `utc_offset_seconds`; `weather_windows.go` zapytania w tle), `hud.go` (krótki komunikat `vHud`: podłączona ładowarka, `setBattery`)
- `calls.go`, `calls_windows.go`: połączenia z Discorda. Discord na Windows nie otwiera osobnego okienka połączenia, więc sygnałem jest jego dymek („Ola dzwoni”, „Incoming call”, `callText`/`isCallNote`, tylko gdy dymek by wyskoczył, czyli nie przy wyciszeniu): `addNotif` zamienia go w baner `Kind: "call"` (`callRing`, od razu, zwykły baner wraca do kolejki), a `callWorker` przez 40 s (`callRingMS`, „watch”) szuka przycisków połączenia w głównym oknie Discorda (tylko przyciski, ostrożne słowa `callButtonsMain`: bez gołego „Accept” i bez „Rozłącz”). Bez przycisku Odbierz/Odrzuć: przycisk z dymka albo `OpenNotif` (`callFallback`). Małe okna Discorda z przyciskami też dają baner (`callState`). W dzienniku tylko „ring/incoming/accept/decline”, bez nazw
- Osobne okna (interfejs `panel` w `setwin.go`, własne strefy `ui.zone`, łapka przez `clickable()`): `setwin.go` okno ustawień (kategorie `sections()` budowane w każdej klatce z deklaratywnych wierszy `srow`, które wywołują te same `is.click(...)` co wyspa; wyszukiwarka `findKey` bez polskich znaków; „O programie” pod kartą programu), `welcome.go` ekran powitalny (`whatsNew`, `tips`; otwiera go `noteVersion` przy nowej wersji albo instalacji). `panel_windows.go`: zwykłe okno Windows (pasek tytułu w kolorze tła przez DWM, DPI, `SetDIBitsToDevice` w `WM_PAINT`, odświeżanie co 0,5 s w `refreshWins`). Platforma: `Window("settings"|"welcome")`, `Quit()`. Menu „Ustawienia…” i przycisk obok zakładek ustawień na wyspie (`swopen`) otwierają okno; ustawienia na wyspie zostają
- `clocks.go`, `edit.go`, `chat.go`, `discord.go`, `sound.go`, `canvas.go`, `font.go`, `icons.go`, `lang.go`
- Windows: `main_windows.go` (okno, pętla, czcionki Segoe UI, bateria z `GetSystemPowerStatus` co 30 s), `winapi_windows.go`, `system_windows.go` (powiadomienia, UIA), `player_windows.go` (SMTC, głośność aplikacji), `reply_windows.go`, `clipboard_windows.go`, `discord_windows.go` (lokalne RPC Discorda)
- `vt_windows.go`: indeksy vtable i IID, generowane przez `gen_vt.py` z metadanych windows-rs
- `rsrc_windows_amd64.syso`: ikona i manifest, zbudowane z `wyspa.rc`
- `prevfonts/`: czcionki tylko do testów i podglądu (licencje obok)

Dane użytkownika: `%APPDATA%\Dynamic Island` (`ustawienia.json`, `discord.dat`, `log.txt`, `crash.txt`). Do diagnozy proś o `log.txt` (menu → otwórz folder z logami).

## Ostatnio zrobione

- 1.1: aktualizacje z GitHuba (sprawdzanie przy starcie i co 6 godzin, aktualizacja jednym kliknięciem, opcjonalnie automatyczna).
- 1.2: styl Notch (wycięcie przyklejone do górnej krawędzi, druga aktywność jako mały notch obok, animowane przełączanie).
- 1.3: naprawiona aktualizacja („Nie udało się podmienić pliku programu”): pobieranie do `%TEMP%`, dłuższe ponawianie przy blokadzie przez antywirusa lub OneDrive, zgoda administratora dla Program Files, osobny komunikat, gdy antywirus zablokuje plik, „Instaluję…” po pobraniu. Wersje 1.1 i 1.2 aktualizują się jeszcze starym kodem, więc przejście na 1.3 może wymagać ręcznego pobrania. Do tego: napisy do muzyki z LRCLIB (z gradientem w kolorze okładki), data, godzina i bateria na górze rozwiniętej wyspy (zegar można ukryć), Ctrl + kółko zmienia strony, ikony stron na dole albo wysuwane kropki (do wyboru w Wyglądzie), napisy na małej wyspie, gradient pulsujący w rytm basu 125 Hz, przesuwane przejścia między stronami, wielkość 100% = 105%, godzina na górze prawdziwym Segoe UI Bold (`bold`), tekst piosenki najgrubszym Segoe UI Black (`heavy`). Zrzuty w `docs/` złożone z podglądów `PREVIEW_FLAT=1` (hero: 10_pmedia, 90_t15, 38_pnchat, 94_laps; themes: 93_tblue, 51_light; notch: 59_notch2 i 59_notchp z `PREVIEW_DESK`; lyrics: 04b_lyrics nad 10b_plyrics).
- 1.4: połączenia z Discorda (Odbierz/Odrzuć/Zignoruj na wyspie), strony Woda, Lista zadań i Pogoda (Open-Meteo, miasto w ustawieniach), komunikat o podłączeniu ładowarki, osobne okno ustawień z wyszukiwarką, ekran powitalny nowej wersji (zastąpił baner „Zaktualizowano do wersji”). Zrzuty: `docs/pages.png` (1r_weather, 1l_todo, 1o_water), `docs/alerts.png` (1u_call, 1q_waterbanner, 1j_charge), `docs/settings.png` (s2_setlook i w1_welcome w ramce okna). Gałąź `Dynamic-Island-1.4` powstała od `Dynamic-Island-1.3`, bo 1.3 nie była jeszcze scalona: PR 1.4 dopiero po scaleniu 1.3.
- Repozytorium opublikowane: `main` z wersją 1.2, `.gitignore`, licencja MIT, sekcja *Author* w README, w testach bez prawdziwych imion. `SECURITY.md`: luki zgłaszane prywatnie przez Security → Report a vulnerability. Reguły na GitHubie blokują usuwanie i force push `main` oraz zmianę tagów `v*`.
