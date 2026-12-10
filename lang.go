package main

// Język programu: teksty w kodzie są po angielsku, a tr podaje polski odpowiednik.

import "sync/atomic"

var polish atomic.Bool

func tr(s string) string {
	if polish.Load() {
		if p, ok := pl[s]; ok {
			return p
		}
	}
	return s
}

var pl = map[string]string{
	// ogólne
	"now": "teraz", "yesterday": "wczoraj", "%d min": "%d min", "%d h": "%d godz.", "%d days": "%d dni", "App": "Aplikacja",
	"Media Player": "Odtwarzacz", "New notification": "Nowe powiadomienie",
	// ustawienia
	"General": "Ogólne", "Display": "Widok", "Appearance": "Wygląd", "Language": "Język", "Show seconds in the clock": "Pokazuj sekundy w zegarze",
	"Tabs": "Katalogi", "Music": "Muzyka", "Timer": "Minutnik", "Stopwatch": "Stoper", "Alarm": "Alarm", "Notifications": "Powiadomienia",
	"Automatic": "Automatycznie", "Hides when a window is maximized": "Chowa się przy zmaksymalizowanym oknie",
	"Always visible": "Zawsze widoczna", "Even when nothing is happening": "Także wtedy, gdy nic się nie dzieje",
	"When active": "Gdy coś działa", "Stays on during music, timer or stopwatch": "Cały czas przy muzyce, minutniku lub stoperze",
	"Fully hidden": "Całkowicie schowana", "Slides out when you point at the top edge": "Wysuwa się po najechaniu na górę ekranu",
	"Notification sound": "Dźwięk powiadomień", "Expand on hover": "Rozwijaj po najechaniu", "Show in full screen too": "Pokazuj też na pełnym ekranie",
	"Scroll wheel changes system volume": "Kółko zmienia głośność systemu", "Start with Windows": "Uruchamiaj razem z Windows",
	"Background": "Tło", "Accent": "Akcent", "Opacity": "Krycie", "Corners": "Rogi", "Size": "Wielkość", "Edge gap": "Odstęp", "Position": "Położenie",
	"Center": "Środek", "Left %d": "Lewo %d", "Right %d": "Prawo %d", "Cover art": "Okładka", "Square": "Kwadrat", "Round": "Okrągła",
	"Default": "Domyślny", "Reset to default": "Przywróć domyślne", "Style": "Styl", "Island": "Wyspa", "Notch": "Notch",
	// Discord
	"Exact replies": "Dokładne odpowiedzi", "Waiting for Discord to start…": "Czekam na uruchomienie Discorda…", "Connected": "Połączono", " as ": " jako ",
	"Replies go exactly where the person wrote to you: any server, any channel or a private chat.": "Odpowiedź trafia dokładnie tam, gdzie ktoś napisał: na serwer, kanał albo do prywatnej rozmowy.",
	"No notifications from Discord since the start":                                                "Od uruchomienia brak powiadomień od Discorda", "Last notification from Discord: ": "Ostatnie powiadomienie od Discorda: ",
	"Disconnect": "Rozłącz", "For private chats and every server. You don't need your own.": "Prywatne rozmowy i każdy serwer. Nie musisz mieć własnego.",
	"1.  In the Developer Portal, click New Application":    "1.  W portalu Discorda kliknij New Application",
	"2.  Open OAuth2 and add the redirect http://localhost": "2.  W OAuth2 dodaj przekierowanie http://localhost",
	"3.  Paste the Application ID and Client Secret here":   "3.  Wklej tu Application ID i Client Secret",
	"Open Developer Portal":                                 "Otwórz portal Discorda", "Connecting…": "Łączę…", "Click Authorize in the Discord window": "Zatwierdź dostęp w oknie Discorda", "Connect": "Połącz",
	"Paste the Application ID and Client Secret first.":    "Najpierw wklej Application ID i Client Secret.",
	"Discord doesn't recognize this Application ID.":       "Discord nie rozpoznaje tego Application ID.",
	"Wrong Client Secret. Copy it again.":                  "Zły Client Secret. Skopiuj go jeszcze raz.",
	"Add the redirect http://localhost in the OAuth2 tab.": "Dodaj przekierowanie http://localhost w zakładce OAuth2.",
	"Access wasn't approved in Discord.":                   "Dostęp nie został zatwierdzony w Discordzie.",
	"Discord asks you to connect again.":                   "Discord prosi o ponowne połączenie.", "Couldn't reach discord.com.": "Brak połączenia z discord.com.",
	"no answer from Discord": "Discord nie odpowiada.", "Direct message": "Prywatna wiadomość", "Group chat": "Rozmowa grupowa",
	// powiadomienia
	" is off in Windows": ": wyłączony w Windows",
	"Turn its notifications back on to see them here. To hide only the pop-ups, turn off banners.": "Włącz jego powiadomienia, żeby widzieć je tutaj. Aby ukryć same dymki, wyłącz tylko banery.",
	"Windows notifications are off": "Powiadomienia Windows są wyłączone", "Turn them back on in Windows Settings to see them here.": "Włącz je w ustawieniach Windows, żeby widzieć je tutaj.",
	"Notifications are off here": "Odbieranie jest wyłączone", "Turn on": "Włącz", "Fix": "Napraw", "Muted: ": "Wyciszono: ", "Unmute": "Włącz", "Show": "Pokaż",
	"New notifications will only go to the list.": "Nowe powiadomienia trafią tylko na listę.", "Muted until you unmute": "Wyciszone do odwołania",
	"Muted until ": "Wyciszone do ", "Muted until tomorrow, ": "Wyciszone do jutra, ", "For 1 hour": "Na godzinę", "Till tomorrow": "Do jutra", "Always": "Na stałe",
	"Hide Windows pop-ups: turn off only the banners  ›": "Dymki Windows ukryjesz, wyłączając same banery  ›", "Mute notifications": "Wycisz powiadomienia",
	"Windows isn't sharing notifications yet.": "Windows nie udostępnia jeszcze powiadomień.", "Allow in Settings": "Zezwól w ustawieniach",
	"No new notifications": "Nie masz nowych powiadomień", "Clear": "Wyczyść", "Notification access needed": "Potrzebna zgoda na powiadomienia",
	"Let apps access your notifications in Windows Settings.": "Włącz w ustawieniach Windows dostęp aplikacji do powiadomień.",
	// odpisywanie
	"Back": "Wróć", "Open app": "Otwórz", "Close": "Zamknij", "Reply": "Odpisz", "Open": "Otwórz", "Ignore": "Ignoruj", "Undo": "Cofnij", "Open Settings": "Otwórz ustawienia",
	"Not now": "Nie teraz", "Dismiss": "Odrzuć", "Opening chat…": "Otwieram rozmowę…", "Sending…": "Wysyłam…", "Sent": "Wysłano", "Reply to ": "Odpisz: ",
	"The chat app isn't responding.": "Komunikator nie odpowiada.", " Your text is on the clipboard: paste it with Ctrl+V.": " Tekst masz w schowku: wklej go Ctrl+V.",
	"Couldn't send because a key was held down.": "Nie wysłano, bo był wciśnięty klawisz.", "This notification is gone, so it can't be replied to.": "Powiadomienie już zniknęło i nie można na nie odpisać.",
	"Text starting with a slash is a command. Send it in the app.": "Tekst z ukośnikiem na początku to polecenie. Wyślij go w aplikacji.",
	"Couldn't open the chat app.":                                  "Nie udało się otworzyć komunikatora.", "Couldn't switch to the chat app.": "Nie udało się przejść do komunikatora.",
	"It's not certain which server this came from, so nothing was sent.": "Nie ma pewności, z którego serwera to przyszło, więc nic nie wysłano.",
	"Couldn't open this conversation, so nothing was sent.":              "Nie udało się otworzyć tej rozmowy, więc nic nie wysłano.", "Couldn't paste your reply.": "Nie udało się wkleić odpowiedzi.",
	"The chat app lost focus, so nothing was sent.":                                                                             "Komunikator stracił fokus, więc nic nie wysłano.",
	"The message box already has other text in it, so nothing was sent.":                                                        "W polu wiadomości jest już inny tekst, więc nic nie wysłano.",
	"Your reply is pasted in the private chat. Check the person, then press Enter.":                                             "Odpowiedź jest wklejona w prywatnej rozmowie. Sprawdź osobę i naciśnij Enter.",
	"Your reply is pasted in the chat. Check it's the right conversation, then press Enter.":                                    "Odpowiedź jest wklejona. Sprawdź, czy to właściwa rozmowa, i naciśnij Enter.",
	"The conversation changed, so nothing was sent.":                                                                            "Rozmowa się zmieniła, więc nic nie wysłano.",
	"Discord doesn't say which server this came from, so it can't be sent safely from here. Turn on Exact replies in Settings.": "Discord nie podaje, z którego serwera to przyszło, więc nie da się stąd bezpiecznie odpisać. Włącz Dokładne odpowiedzi w ustawieniach.",
	"This message couldn't be matched to a channel, so it can't be sent safely from here.":                                      "Nie udało się ustalić kanału tej wiadomości, więc nie da się stąd bezpiecznie odpisać.",
	// muzyka, minutnik, stoper, alarm
	"This player doesn't allow seeking": "Ten odtwarzacz nie pozwala przewijać", "Nothing playing": "Nic teraz nie gra", "Play music in any app": "Włącz muzykę w dowolnej aplikacji",
	"This player doesn't share track time": "Ten odtwarzacz nie podaje czasu utworu", "Enter to start, Esc to cancel": "Enter – start, Esc – anuluj", "Start timer": "Włącz minutnik",
	"Blur":                     "Rozmycie",
	"Off":                      "Wył.",
	"Not available on this PC": "Niedostępne na tym komputerze",
	"With blur on, screenshots and recordings don't show the island": "Z rozmyciem wyspy nie widać na zrzutach i nagraniach ekranu",
	"ends at ": "koniec o ", "paused": "wstrzymany", "Ready to start": "Gotowy do startu", "Press the flag to record a lap": "Flaga zapisuje okrążenie", "Stopped": "Zatrzymany",
	"Once": "Jeden raz", "Every day": "Codziennie", "Snoozed": "Drzemka", "Time's up": "Czas minął", "Repeat": "Powtórz", "Snooze": "Drzemka", "Stop": "Stop",
	"Alarms": "Alarmy", "No alarms": "Brak alarmów", "Add an alarm with the plus button": "Dodaj alarm przyciskiem plus", "Label, e.g. Wake up": "Opis, np. Pobudka", "Delete": "Usuń", "Done": "Gotowe",
	// aktualizacje
	"Updates": "Aktualizacje", "Not checked yet": "Jeszcze nie sprawdzano", "Checking for updates…": "Sprawdzam aktualizacje…",
	"You're up to date, checked at %s": "Masz najnowszą wersję, sprawdzono o %s", "Version %s is available": "Dostępna jest wersja %s",
	"Downloading version %s…": "Pobieram wersję %s…", "Installing version %s…": "Instaluję wersję %s…", "Installing…": "Instaluję…", "Restarting…": "Uruchamiam ponownie…", "Version %s is installed": "Zainstalowano wersję %s", "Restart now": "Uruchom ponownie", "What's new in %s": "Co nowego w %s",
	"Check for updates": "Sprawdź aktualizacje", "Checking…": "Sprawdzam…", "Update to %s": "Zaktualizuj do %s", "Try again": "Spróbuj ponownie",
	"Check for updates automatically": "Sprawdzaj aktualizacje automatycznie", "Install updates automatically": "Instaluj aktualizacje automatycznie",
	"Updates come from GitHub. Your settings stay.": "Aktualizacje pochodzą z GitHuba. Ustawienia zostają.",
	"Update available": "Dostępna aktualizacja", "Update": "Zaktualizuj",
	"Version %s is ready to install. Your settings will stay.": "Wersja %s jest gotowa do instalacji. Ustawienia zostaną zachowane.",
	"Updated to version %s": "Zaktualizowano do wersji %s", "All your settings are kept.": "Wszystkie ustawienia zostały zachowane.",
	msgNet:   "Brak połączenia z GitHubem. Sprawdź połączenie z internetem.",
	msgBusy:  "GitHub jest teraz zajęty. Spróbuj później.",
	msgNoExe: "Nowa wersja nie ma pliku programu do pobrania.",
	msgBad:   "Pobrany plik jest uszkodzony. Spróbuj ponownie.",
	msgWrite: "Nie udało się podmienić pliku programu. Pobierz nową wersję z GitHuba.",
	msgStart: "Aktualizacja jest zainstalowana i zadziała przy następnym uruchomieniu programu.",
	// napisy do muzyki
	"Looking for lyrics…": "Szukam tekstu piosenki…", "No lyrics for this song": "Brak tekstu tej piosenki",
	"Couldn't load lyrics. Check your internet connection.": "Nie udało się pobrać tekstu. Sprawdź połączenie z internetem.",
	"Instrumental, no lyrics":                               "Utwór instrumentalny, bez tekstu",
	"Navigation":                                            "Nawigacja", "Icons": "Ikony", "Dots": "Kropki",
	"Charging": "Ładowanie", "Charger connected": "Ładowarka podłączona",
	"Water": "Woda", "To-Do": "Lista zadań", "Weather": "Pogoda", "Done today": "zrobione dziś",
	"No tasks yet. Add the first one.": "Brak zadań. Dodaj pierwsze.", "Add a task": "Dodaj zadanie", "Type and press Enter": "Wpisz i naciśnij Enter",
	"Water reminder": "Przypomnienie o wodzie", "Drink": "Wypij", "In 15 min": "Za 15 min", "Time for some water": "Czas na wodę",
	"You've had %s of %s L today.": "Dziś wypito %s z %s l.", "Today": "Dziś", "next %s": "następne %s", "Reminders are off": "przypomnienia wyłączone",
	"Goal reached!": "cel osiągnięty!", "Daily goal": "Cel dzienny", "Glass": "Szklanka", "Remind every": "Przypominaj co", "Remove last glass": "Usuń ostatnią szklankę",
	"Sunny": "Słonecznie", "Clear sky": "Bezchmurnie", "Partly cloudy": "Częściowe zachmurzenie", "Cloudy": "Pochmurno", "Fog": "Mgła",
	"Drizzle": "Mżawka", "Rain": "Deszcz", "Snow": "Śnieg", "Thunderstorm": "Burza",
	"Precipitation until about %s.": "Opady mniej więcej do %s.", "Precipitation for the next hours.": "Opady przez najbliższe godziny.",
	"Precipitation likely from about %s to %s.": "Opady prawdopodobne od ok. %s do %s.", "Precipitation likely from about %s.": "Opady prawdopodobne od ok. %s.",
	"No precipitation expected in the next hours.": "W najbliższych godzinach bez opadów.",
	"Good": "Dobre", "Moderate": "Średnie", "Poor": "Złe", "Choose a city": "Wybierz miasto", "Type a city to see its weather.": "Wpisz miasto, żeby zobaczyć pogodę.",
	"Loading the weather…": "Pobieram pogodę…", "Couldn't load the weather. Check your internet connection.": "Nie udało się pobrać pogody. Sprawdź połączenie z internetem.",
	"Feels like": "Odczuwalna", "Humidity": "Wilgotność", "Wind": "Wiatr", "Air": "Powietrze", "Updated %s · Open-Meteo": "Zaktualizowano %s · Open-Meteo",
	"Now": "Teraz", "City, e.g. Warsaw": "Miasto, np. Warszawa", "Searching…": "Szukam…", "Couldn't search. Check your internet connection.": "Nie udało się wyszukać. Sprawdź połączenie z internetem.",
	"No city with that name.": "Nie ma miasta o tej nazwie.", "Type a city and press Enter.": "Wpisz miasto i naciśnij Enter.",
	"Incoming call": "Połączenie przychodzące", "Accept": "Odbierz", "Decline": "Odrzuć",
	"Show the clock": "Pokazuj zegar",
	msgAdmin:         "Folder programu wymaga zgody administratora. Kliknij Spróbuj ponownie i zezwól.",
	msgBlock:         "Antywirus zablokował nową wersję. Pobierz ją z GitHuba.",
	// menu i start
	"Settings": "Ustawienia", "Receive notifications": "Odbieraj powiadomienia", "Notification access…": "Zgoda na powiadomienia…", "Open log folder": "Folder z dziennikiem błędów", "Quit ": "Zamknij ",
	" is running": " działa", "Click the island to expand it. Right-click to open the menu.": "Kliknij wyspę, żeby ją rozwinąć. Prawy przycisk myszy otwiera menu.",
}
