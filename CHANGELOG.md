# **Teletext64U** changelog

## [3.3.0] - 2026-12-28

### New
- The startup screen got some love after mainly focussing on teletext features inside Teletext 64 Ultimate itself. It starts in multi colour character mode and is displaying a logo that is based on the logo I made earlier for the User's Guide in teletext format. And the startup process got a nice face lift as well.

### Fixed
- NOS Nieuws: paragraphs are no longer held together, leading to more text per page and less subpages needed for a story.
- imagetxt: hold mosaics for a background change right after mosaics (this fixed an issue on CT-TEXT), and the colour code before a single black cell (RAI page 300 frame edge does not have 2 black cell anymore).
- All editions switch to 40Mhz via turbo registers (C64 Ultimate/Ultimate 64 boards); only the UCI version recommends the user to enable turbo registers if they are disabled.


## [3.2.1] - 2026-12-24

### Fixed
- ARD Text: fixed some issues in the html parser.
- DR Tekst-TV: no longer shares a global variable with ARD Text.
- CT-TEXT: TTI output now uses the Czech/Slovak character set with region 1,instead of Serbian/Croatian


## [3.2.0] - 2026-12-23

### Added
- New station: Teletext ČT (Czechia)

### Changed
- TTI.md is up to date and includes all the RAI stations now.
- ARD Text: header row looks like the actual header row on German TV now.
- BBS: added a 'Manual' section for accessing the Teletext 64 Ultimate User's Manual.
- All the .prg files are now compressed with ScanPack for faster load times. Kudos to Scan! https://csdb.dk/release/index.php?id=266851


## [3.1.1] - 2026-12-20

### Fixed
- Textavarp (Iceland) - While giving a demo at HCC Club meeting Maarsen I saw that the colours where gone and the lay-out was shifted a bit. I fixed the span style color parser and added a post-fix for pages 302-320: the mosaics "Tv íþróttafréttir" header of the sport pages showed only 1 row instead of 2. Now it shows both rows and respects the date on row 2.


## [3.1.0] - 2026-12-17

### New: PetsciiProxy Teletext BBS
- Connect to petsciiproxy.nl port 6400 from any BBS or terminal program. It supports both PETSCII and ANSI.
- Start your own PetsciiProxy with -bbs [port number] and you'll see this message at startup: 'Teletext BBS: callers welcome on port 6400'
- The BBS feature was requested by ChrisKewl.
- AI disclosure: This new feature (bbs.go) was made by Claude using Opus 5.5 Medium.

### Fixed
- NOSNEWS and FORUM64 used row 25 (the Fastext row) as a normal Teletext row. The according template .bin files where adjusted: the last row and the row before that were simply swapped.

### Changed
- ZDftext is offlince since 23-10-2026; petsciiproxy now checks once a day if it is online. If not, it will serve the old pages and checks again after 24hrs.

### Note
- You can also enjoy all the Teletext services supported by PetsciiProxy via this website: https://bollenstreekmedianetwerk.nl/ttxweb/?page=101&service=NOS-TT
- Choose any station via the user interface.
- How this works: PetsciiProxy's TTI output is used as input for ttxweb.


## [3.0.0] - 2026-12-13

### New
- Universal Translator - translates a teletext page into another language. PetsciiProxy calls Anthtropic's Haiku 5.5 via an API with instructions and constraints on how to translate, in such a way that the translated text fits and respects the lay-out and control codes of the original Page. Translations take about 2 to 5 seconds per page, depending on the number of translation retries needed. 
- This feature is currently only available on PetsciiProxy.nl.
- Target languages are: English UK or US, Croatian, Danish, Dutch, Finnish, French, German, Hungarian, Icelandic, Italian, Norwegian, Polish, Portuguese, Slovenian, Spanish and Swedish.

### Added
- New station: Gazeta TV Polstat (Poland). Note: This station uses the exact same teletext system as Telegazeta.
- New station: RTV SLO Teletekst (Slovenia)
- New station: HRT Teletekst (Croatia)
- New station: Nemetext (UK) - a TTI based service from Jamie Nemeth: https://www.jamienemeth.co.uk/
- (edited) New station: RAI Televideo with all it's regional services (Italy). Note: the .go source is not provided yet. RAI is only available on petsciiproxy.nl and is considered a test version which uses the general imagetxt.go conversion method. In a future this will be replaced by a dedicated .go file which will offer much better compatibility with the RAI Televideo service and is being developed by Giancarlo Traccitto.

### Changed
- Station select menu: The first window shows languages/regions. The second window the stations. Note: the previous menu system is still available in code, and can be activated with a compiler switch.


## [2.11.0] - 2026-11-29

### Added
- New station: CRYPTEXT (USA) - fed by live US public data. https://github.com/Mattbusel/cryptext
- New station: Textavarp (Iceland) with support for Icelandic local characters in the teletext-bold-is-g2.bin/teletext-thin-is-g2.bin files.

### Added PetsciiProxy
- TTI support. Add /T to the URL and receive a TTI page with all subpages in it. See 
TTI.md for more info.
- rai_stub.go - added to be able to go forward with releases; the developer can continue working on optimizing RAI Televideo (Italy).

### Fixed
- ARD-TEXT: a non existing page previously returned the content of the next page. This is now detected via ARD's redirect and answered with 404.
- ZDFtext/ZDFinfo/ZDFneo/3sat: a server error (5xx) no longer counts as "reachable". The station goes into a 5-minute offline backoff instead of being fetched on every request.
- SVT-TEXT: 'index out of range [-1]' when a page has a mosaic character in column 0.
- Some encoder improvements that benefit MTVA, Telegazeta, Antena 3, La Sexta and RTP.

### Work in progress (not yet in this release)
- RAI Televideo and all RAI regional services: Alto Adige, Abruzzo, Basilicata, Calabria, Campania, Emilia Romagna, Friuli V.G., Lazio, Liguria, Lombardia, Marche, Molise, Piemonte, Puglia, Sardegna, Sicilia, Toscana, Trentino, Umbria, Valle D'Aosta, Veneto (Italy)


## [2.10.0] - 2026-11-15

### Added 
- New stations: Antena 3 & laSexta (Spain, both from Atresmedia)
- New station: RTP Teletexto (Portugal)
- New (technical) feature: language specific G2 character sets. A station can support its own set of extra national characters, loaded from the server when switched to a station of that language. Applied for the new Spanish  (Á É Í Ó Ú Ñ Ç Ü º ª °) and Portugese (Á É Í Ó Ú Ã Ç Õ À Â Ê Ô ã õ º ª °â ê ô) stations. These are stored in teletext-bold-XX-g2.bin/teletext-thin-XX-g2.bin files. With XX=sp for Spanish and XX=pt for Portuguese.

### Fixed
- DR Tekst-TV: post-fix page 200 offset afjusted.

### Notes about the added Teletext services
- All of the added services use the same FAB Teletext system. The FAB system (https://www.fab-online.com/teletext/) is also used by Telegazeta. They all have the same PNG image size, same font and some navigation html. So it took not too much effort to add support for these services.



## [2.9.0] - 2026-11-12

### Added 
- New stations: Telegazeta TVP 1, 2, 3, Kultura, Historia, Sport and Polonia (Poland).
- ? key (or Shift-Slash) selects previous station.
- £ key: enter and go to a 2 digit subpage number.
- LICENSE (GPL-3.0-or-later), THIRD-PARTY-NOTICES, and Teletext64U source.

### Removed 
- Printing in colour (Shift-P). I had to remove this feature because I needed the memory to support the Polish national characters for the new Telegazeta services. Note: it can be activated again with a compiler directive for future use.

### Changed
- Station select menu has two layers now, due to the growing number of stations. Stations that have multiple variants, like ORF for example, are grouped in a submenu now. So the main item is ORF, and the submenu items are: ORF 1, ORF 2, ORF III an ORF Sport+. Stations that are grouped have a '>' at the end to indicate the submenu.
- The RUN/STOP key / right mouse button cancels the station select menu, or steps back from the submenu to the main station select menu. Note: In previous versions you always had to pick a station.
- Station menu: added a new 'Nordic' language section for DR Tekst-TV (Denmark), SVT Text (Sweden),Yle Teksti-TV and HBN Teksti-TV (both Finland). And changed station ordering.
- F4 key toggles Stopwatch ON/OFF (formerly Commodore+S key combo).

### Fixed
- MTVA Text (Hungary) is available again by processing the GIF image and turn it into Teletext data.
- nostt.go code improved; it caused an issue on page 718. And I made a custom double height/normal height case for page 751 'treininformatie actueel'.
- Teletext64U WIC stand alone edition: always showed mouse pointer after startup. Now the pointer has to be moved first before it gets shown, like the other editions.
- ARD-TEXT: 'ARD-TEXT' position shifted 1 column right to make room for the 'busy dots'.
- Entering half of a new pagenumber and deciding to go to another page, for example with the + key, did not clear the entry state.
- A plus between pagenumbers is a valid prefix or suffix now when looking for pagelinks, e.g. 840+842+844+845 will lead to 4 page links.


## [2.8.0] - 2026-10-09

### Added 
- NDR TEXT - Norddeutschen Rundfunk, a German teletext service
- Teletekstarchief.nl - A Dutch archive of NOS Teletekst pages from the past. It's called NOS Archief in Teletext64U in the station menu, because the full Teletekstarchief.nl text was too long for the menu item.
- stand alone Ultimate edition - teletext64-uci.prg. It connects to petsciiproxy.nl and stores user preferences on the server, just like the Meatloaf and WiC64 editions.
- Print function (P) - send the current page to the printer (device 4 on IEC us). Only a Commodore MPS printer is supported. The print feature is not yet available in the Meatloaf edition due to a bus conflict on device #4. 

### Removed
- MTVA Teletext (Hungary) - not deleted in code, but as a station in Teletext64U, because the site that served the Teletext pages in HTML format is not online anymore for unknown reasons.


## [2.7.1] - 2026-09-28

### Fixed PetsciiProxy
- added serving of teletext64 .tti fallback (User's Guide)


## [2.7.0] - 2026-09-27

### Added
- 1351 (compatible) mouse support on port 1. The mouse pointer will show itself if the user moves the mouse. The driver will be downloaded automatically at startup. Page numbers and fastext links can be selected by hoovering over them. Left click selects the page and right click steps back. Top left is a mouse menu button. When clicked, a tiny menu appears with some further navigation options. 
- A brand new User's Guide as a Teletext service (press F8). It was born because I needed some free memory for the mouse support. So I ditched the help screen and replaced it with this. Right now there is the Key Bindings page on 101. A-Z index on 199, Installation section on 200, General Info pages on 300 and the available Teletext services on 400.

### Changed
- The built-in Teletext fonts have been removed from the PRG file to free up memory for the new features. They are embedded in the PetsciiProxy server and will be downloaded when Teletext64U starts.
- T is now used to toggle between the bold and thin fonts. Previously, T was used to switch to the thin font, while B was used to switch to the bold font.

### Fixed
- If Cycle Time was set in a .TTI file, and there were no subpages, then C64U requested the next non existing subpage if the cycle time was due. The server served the page resulting in an infinity number of the same pages, with increased file number. E.g. page 307-0 was requested with a CT=30 in the header. This would result in the server producing 307-0, 307-2, 307-3, 307-4 and so on. With this fix, when cycle time is due, the program does not automatically increase the subpage number.


## [2.6.1] - 2026-08-26

### Added
- The Meatloaf editon has it's own short code now. It can be loaded like this: LOAD "ML:TELETEXT64",8

New stations:
- BMN1 Bollentekst (The Netherlands)
- HBN Teksti-TV (Finland) - Helsinki Broadcast Network: A recreation of Teksti-TV in the 1990s.
- MTVA Teletext (Hungary)

### Changed
- The boot screen of the Meatloaf edition is now similar to that of the single-PRG WiC64 edition.
- The Meatloaf edition now checks the device number from which the program was loaded.
- Changed the way local national characters are handled. Separate font files have been created for the G2 character sets. A full ETS 300 706 teletext implementation was not possible due to the C64's memory limitations, so the implementation is loosely based on G2. As a result, all specific Hungarian characters are now supported.

### Fixed
- Corrected an extended ASCII mapping and a wrongly skipped mosaic/held-char check.

### Notes on MTVA Teletext 
- Don't expect a perfect representation because the HTML source I'm working with is a bit sloppily put together. And it does not provide graphics, only text. I recreated the TXT logo on page 100. Maybe I'll do some more in the future.
- Important to note: numerous pages are unavailable and only display a double height text. Rougly translated it says: "Our task is to conduct a comprehensive review of the online news services of the public media. We kindly ask for your understanding and patience during this period, as we work towards creating an independent and reliable public media service. Thank you."


## [2.6.0] - 2026-08-22

### Added
- Support for Meatloaf! If you’re unfamiliar with this great device, check out these websites for more information: https://meatloaf.cc/ and https://github.com/idolpx/meatloaf. I am only providing a single PRG version (at this moment). User preferences are stored on the PetsciiProxy server. 
- Important: Meatloaf firmware needs to be updated because a new command has been added that reads out the MAC address of your Meatloaf device. Just like the WiC64 edition, the MAC address is used to uniquely identify users.

### Notes on Meatloaf
- Building in support was super easy! Why? Because the default cbm_open(), cbm_read() and cbm_close() functions could be used.
- This release was not published on GitHub; instead it was shared with the Meatloaf Discord group for testing purposes only! 


## [2.5.0] - 2026-08-13

### Added
New stations: I did something new here and created teletext services out of RSS feeds.
- NOS Nieuws (Netherlands) - Based on https://nos.nl/feeds
- Forum64 (Germany) - Based on https://www.forum64.de/index.php?thread-list-rss-feed/

### Notes 
- I wanted to use the orange colour for the Forum64 logo and for the index and story pages for the Dutch Royal Family on NOS Nieuws. Orange is not supported by level 1.x teletext. I re-used the not implemented TCC_DOUBLE_WIDTH (0x0E) for TCC_ALPHA_ORANGE and TCC_DOUBLE_SIZE (0x0F) for TCC_MOSAIC_ORANGE.
- The Forum64 RSS feed offers very little content at this moment, only the last 20 forum updates. The website itself offers way more. Due to restrictions that data cannot be parsed right now. 


## [2.4.1] - 2026-08-04

### Changed PetsciiProxy
- Main.go was more than 7000 lines. I have split the code into files per station/parser and some general files
- Removed the YLE Teksti-TV default info page from code and put it into: assets/tekstitv-info.bin


## [2.4.0] - 2026-08-03

### Added
New stations:
- hr-text / Hessischer Rundfunk (Germany)
- SWR Baden-Württemberg (Germany)
- SWR Rheinland-Pfalz (Germany)
- SRF 1 (Switzerland, German)
- SRF zwei (Switserland, German)
- SRF info (Switserland, German)
- RTS 1 (Switserland, French)
- RTS 2 (Switserland, French)
- RSI LA 1 (Switserland, Italian)
- RSI LA 2 (Switserland, Italian)

### Changed
- All the cursor keys are now used for Quick page link navigation. You can also use WASD. Pressing E will bring you to the highlighted pagenumber, if available. Q takes you back were you came from.
- The , and . keys are now used for stepping through subpages. 
- The / key is now used for changing stations carousel style.
- Help screen is updated. 


## [2.3.1] - 2026-07-29

### Changed
- The station menu (M) now has two columns, providing room for many more stations in the future. Teletext stations are grouped by language. Currently, there are three groups: German, English, and Other. This menu layout has also been applied to the CONFIG program and the standalone WiC64 edition (accessible via F2).

### Added
- Support for the û. First noticed when Dutch NOS-TT used it in 'skûtsje' (Frisian language)


## [2.3.0] - 2026-07-26

### Added
- New station: WDR-Text (Germany). If a page has subpages there will be an indicator bottom right. For some reason WDR doesn't include this within the teletext page itself.


## [2.2.0] - 2026-07-25

### Added Teletext64U
- New **Quick Navigation** feature: Use the left/right cursor keys to cycle through highlighted linked subpages, shown in light red on white (or vice versa, depending on the background colour). Press RETURN to jump directly to the highlighted page number. Super handy! Why? Because you can now quickly browse linked pages and jump back to previously visited pages using just one hand on the right side of the C64 keyboard.  
- Animated Loading Dots: When a page fetch takes longer than 0.5 seconds, Teletext64U displays alternating dots to indicate that it requires more time. In normal use, this new feature remains invisible. I first experienced a severe slowdown—and even downtime—with Teefax, which suddenly became sluggish or completely unreachable. If a service is unavailable, a previously cached page is served as a fallback. Note: This feature is only implemented in the Ultimate edition. In the WiC64 edition, the library implementation disables interrupts and handles the HTTP GET as an opaque, atomic, blocking call, making it impossible to check the connection status after 0.5 seconds.

### Added PetsciiProxy
- Added per-page freshness caching: repeated requests for the same page are served straight from disk instead of re-fetching online every time. If a page is older than 60 seconds a fresh page will be fetched.
- Added per-station outage detection: once a station's backend stops responding, PetsciiProxy stops retrying it on every request and just serves the last cached page (or 404) for 5 minutes before automatically trying again.
- Added a general function that scans a teletext page for linked pagenumbers. If found, they will be added to the header section of the teletext page served.
- Log shows when a page was served from cache instead of fetched live.

### Notes 
- With this release, it is important to use both the updated petsciiproxy server and Teletext64U. A new header field has been introduced with this release (lnk=nnn,rr,cc,h), where nnn is the pagenumber, which could be page 404. Previous versions of Teletext64U scanned the incoming HTTP response for a 404 to determine if a page exists. This new version double-checks if the 404 appears on a lnk= or ftl= line. The effect of using older Teletex64U versions is that an existing page -such as page 400 with links to 4xx pages- will be falsely flagged as a 'not found', resulting in a red P400 in the top left corner.


## [2.1.1] - 2026-07-16

### Added
- New station: SPARK - TVARK teletext, more info on https://tvark.org/
- PetsciiProxy new target: raspberrypi-1B - specifically for the Pi 1 and Pi Zero (W) models.

### Changed Teletext64U
- Loading / saving the config was bound to device 8. Now the device number is read at program start and used for loading and saving. Device range supported: 8 to 11. Thanks to Arndt for pointing me on this issue.
- Pagenumber top left is shifted 1 position to the right; aligns better with the teletext page.

### Fixed
- The WiC64 D64 version now stores the user preferences on disk again, like it used to. Note: the WiC64 stand alone PRG version is the one that is used on the WiC64 Portal and can also be run locally with going to the portal first.

### Notes 
- Updated Teletext64U Notes.pdf in docs folder.
- Teletext64WiC64.d64 is renamed to Teletext64W.d64.


## [2.1.0] - 2026-07-11

### Added
- Chunkytext, Webfax 1, Webfax 2 (UK)
- Added support for weird pagenumbers (like 10A) on Chunkytext. This means you can play Fun and Games on page 150! Note: I am aware that Teefax also uses weird pagenumbers; I have to look into that.


## [2.0.2] - 2026-07-09

### Changed Teletext64U
- WiC edition: backarrow key Loads and runs the WiC64 portal program. Implemented using https://github.com/WiC64-Team/wic64-library#wic64_enter_portal
- Uparrow key now steps back through previously visited pages (the key right to the *-key).
- Updated the help screen.


## [2.0.1] - 2026-07-07

### News
- Teletext64 is now hosted on the WiC portal under 'Apps'.

### Fixed
- The WiC64 edition now also runs within VICE emulating the WiC64.
- ZDF parser improved, thanks to feedback from a user on Forum64. 


## [2.0.0] - 2026-07-04

### New!
- Teletext64 now has its own dedicated, super-fast PetsciiProxy server at petsciiproxy.nl! No local proxy installation required.

### Changed Teletext64U
- WiC64 edition: This is a PRG-only version that always connects to petsciiproxy.nl. The CONFIG program and the UT64.CFG file have been removed from the D64 image and are no longer required. User settings are stored on the PetsciiProxy server.
- Ultimate edition: This version still includes the complete D64 image and stores user settings locally. The CONFIG program now includes a new option that lets users choose between the petsciiproxy.nl server and a locally running PetsciiProxy instance by entering its IP address and port.

### Changed PetsciiProxy
- DR Tekst-TV: applied cyan header/highlights on page 202

### Notes on the petsciiproxy.nl server
- Time zone on the server set to Europe/Amsterdam (CEST, +0200).
- YLE Teksti-TV is not supported yet, because of the personal API key. I'll have to implement a solution for this.


## [1.8.1] - 2026-06-30

### Added
- CONFIG program: Added the option to set the minimum cycle time (in seconds); 0 uses the default cycle time.
- CONFIG program: Added descriptive help text for each configuration item.


## [1.8.0] - 2026-06-27

### Added
- ORF 1, ORF 2, ORF III and ORF Sport+ (Austria), including auto rotating subpage support.
- Auto rotating subpage support for ARD (Germany), YLE Teksti-TV (Finland) and DR Tekst-TV (Denmark).

### Fixed Teletext64U
- Auto rotating pages is paused while typing a pagenumber.  
- Auto rotating pages: STOP indicator in header row always visible after manually going up / down a subpage.
- Adding ORF exposed a number of issues in the teletext engine. These have been fixed. 
- Local language character $40 (YLE: É, ZDF/ORF: §) now maps to @.
- Pressing fastext keys F1-F7 after a page not found (red pagenumber top left), no longer request page 000.

### Fixed PetsciiProxy
- ZDF: Fixed the weather map on pages 171 and 172: mosaics are now converted back to proper teletext spec (ETS 300 706) with seperated mosaics and hold mosaic control codes. This results in a map exactly like on TV. So no more black open gaps in the map.
- ZDF: Fixed row 2 issue banner / section.


## [1.7.0] - 2026-06-16

### Added
- Carousel support: subpages automatically rotate every 10 seconds, or after a specific cycle time set for a page (Ceefax/Teefax). Use the space bar to toggle STOP/CONTinue rotating (like on a TV-remote).
- Subpage navigation support is available for Ceefax, Teefax, NOS-TT, ZDF, 3SAT & SVT.
- ô character 
- C= + 'S' toggles stopwatch ON/OFF. It's meant for testing purposes. When ON, you'll see the jiffy count bottom left (1 jiffy = 1/60 of a second) after each page is fetched and rendered.

### Changed Teletext64U
- Start screen shows version number and is more informative.
- No more font loading at startup; all the fonts are part of the the prg now.
- Fetching teletext pages is now significantly faster. Stock C64 users with a WiC64 will definitely notice the difference; pages load about 2.5 times faster, bringing the total fetch-and-render time to under one second! (on my system that is) Note: Stock C64 users with an Ultimate-II+ cartridge won't see this performance boost yet, as the UCI version of Teletext64U has not yet been updated with the optimized code.
- The station select menu (M) reacts slightly faster. In the previous version the entire menu list was drawn at every key press. Now only the newly and previous selected menu items are redrawn.
- Navigation keys are now checked while rendering a teletext page. This means that the user can change pages while the page is being fetched, resulting in faster navigation.
- Navigating subpages wraps around now; from last subpage back to first (and vice versa if the last page is known).

### Fixed Teletext64U
- The teletext End Box control code ($0A) is handled now; in previous versions 'å' characters were displayed instead of an empty space.

### Changed PetsciiProxy
- DR Tekst-TV: Add support for VM Fodbold 2026 (world cup soccer) pages from 530 and up.
- Ceefax/Teefax: Cycle time info from TTI data is used and stored in the new ct=n field in the teletext header part. Cycle time will be used when rotating between subpages. n is the delay in seconds.


## [1.6.4] - 2026-05-27

### Added
- Help screen (F8)

### Fixed
- YLE Teksti-TV: é and € will be shown now

### Changed
- RunMeFirst.cfg: Turbo Control changed from Manual to C64U Turbo Registers. CPU Speed=40Mhz is removed.
- Teletext64: Sets CPU speed to 40Mhz at runtime.
- Teletext64: Using VIC-II bank 2 for teletext bitmap -> more available memory for extending the program with new features.  
- Teletext64: The fonts are split up into smaller parts. Now there are seperate font files for characters and mosaics. I also created a seperate font for 'Latin National Option Sub-sets' (ETSI EN 300 706 V1.2.1), currently supporting: English, French, Swedish/Finnish, German, Spanish/Portugese and Italian. This set could be extended in the future when adding new teletext services. Visible characters start at $20, everything below is used for extended ASCII character support.
- Teletext64 Wic64 version: removed beta debug screen, so no more change in border colour with error codes when a page doesn't exist. Several people have confirmed it works on both original C64s and Ultimates.


## [1.6.3] - 2026-05-20

### Added Teletext64U (both Ultimate and WiC64 edition)
- menu 'M': station select list - new feature: quick select item by pressing the 1st letter of the station. Cycles through stations if there are multiple stations starting with the same letter like.


## [1.6.2] - 2026-05-18

### Fixed
- Teletext64 WiC64 edition: beta #2 should run on a stock C64 and C64 Ultimate and can handle every CPU speed: set Turbo Control to C64U Turbo Registers in the TURBO BOOST menu

### Changed Teletext64U
- Now checks the Turbo Control menu setting; gives message when not set to C64U Turbo Registers. When set, it sets the CPU to 40Mhz at startup


## [1.6.1] - 2026-05-17

### Added
- Teletext64 WiC64 edition - for BETA testing

### Fixed PetsciiProxy
- ZDF: bypasses the x509 validation check


## [1.6.0] - 2026-05-16

### Added
- DR Tekst-TV (Danish teletext)
- Æ, æ, Ø, and ø character support

### Fixed PetsciiProxy
- NOS TT: fine tuned double height / normal height post-fix on pages 703..705, 710, 711 and 713.
- ZDFtext / ZDFinfo / ZDF_Neo / 3sat: These services stopped working on May 15. ZDF added an abuse check (but not always) before the actual teletext page is being served. I added some functions to handle and interact with these checks, if needed. With this fix these teletext services work again (for now).

### Fixed Teletext64U
- Prev/next page numbers now reset after changing stations with 'M'-key.
- The green conceal icon in the header row is steady now (previously flashing).

### Notes on DR Tekst-TV
- This time no html/xml/tti or other format available for this teletext service to work with, only generated teletext images (https://www.dr.dk/cgi-bin/fttv1.exe/100) or plain text (https://www.dr.dk/cgi-bin/fttx2.exe/100) without any colour information.
- For this service I used the plain text service to parse the data. That was the easy part. Using plain text mode and applying colours and mosaics in post-fix was a lot of manual labour. Most -but not all- of the colours per page or page group were reconstructed.
- https://zxnet.co.uk/teletext/editor/ was used to reconstruct some of the mosaics, like the DR-logo, DMI-logo and weather map. 
- Because layout differs per page, and the content is not always fixed, I had to write algoritms to dynamically determine where to apply colour control codes. We have to see over time how stable this is.
-  A note about the red/yellow progress bars for DR1 and DR2 on page 100: They are accurate and calculated based on the start times of the tv-shows and the current time.
- Page 438 has a concealed message regarding summer/winter time (press 'C' to show the message).

### WiC64 support coming in the near future
- It took some effort and it works now. Have to do some more testing before releasing. So stay tuned...


## [1.5.1] - 2026-04-30

### Fixed
- PetsciiProxy, SVT Text: +/- keys not working in Teletext64U due to fixed page numbers in the teletext page header (pn=p_ and pn=n_ values)


## [1.5.0] - 2026-04-25

### Added
- ZDFtext, ZDFinfo, ZDFneo & 3sat (all German language)
- SVT Text: App-id now provided when fetching pages from texttv (?app=teletext64u) - thanks to Pär Thernström
- +/- behaviour: if a teletext service provides info about the previous and next pages on the current page, the +/- keys will use this info to navigate.

### Notes on the newly added teletext services
- ZDF(text): German national public service television
- ZDFinfo: TV station with a focus on documentaries, reports and portraits
- ZDF_neo: TV station for a younger audience (25-49)
- 3sat: provided by ARD, ZDF (both Germany), ORF (Austria) and SRG (Switserland). It is a free-to-air, commercial-free German-language public service television channel focusing on culture, science, and education.


## [1.4.0] - 2026-04-17

### Added
- SVT Text (Sweden)
- The station selection list ('M' key) now wraps from the last item back to the first (or vice versa).
- 'R' - Instant refresh of the current teletext page.
- '←' - Go to previous teletext page (max. 20 steps back). Resets when changing stations.

### Notes on SVT Text
- Some of the teletext pages appear to be quite messy "under the hood"—though that may also be down to my parsing skills. Manual intervention was required on several pages to correct control codes within the code to ensure they display properly. I’m unsure if these issues stem from the API itself or its underlying source. Furthermore, the API’s handling of mosaic characters is unusual; it references GIF images using an obscure numeric coding system with hard-coded colours. While I’ve aimed for completeness, some edge cases may remain. Specifically, the graphic on the weather page (401) is currently inaccurate and requires further work.
- Bottom row: Displays fixed Fastext links and a subpage indicator for user convenience when applicable. For some reason SVT Text rarely provides this most of the time. E.g. https://www.svt.se/text-tv/331 The official SVT Text on the web shows all the subpages at once. Maybe a subpage indicator is available on SVT Text on an actual TV.
- Dates: The header reflects the original publishing date and time from the Teletext page. Since older pages are occasionally still hosted, any "stale" content will display the full date including the year (DD-MM-YYYY). E.g. https://texttv.nu/221 ('Hem › Ekonomi › 221').



## [1.3.1] - 2026-04-06

### Added
- Station list menu. Press 'M' to display, use cursor up/down and RETURN to select.
- ó and î character support.
- Improved character draw speed by 50%. Note: because the data is also being fetched from the server and processed while displaying the teletext page, the practical increase is around 10%. The improvement will be noticable on original 1 Mhz C64 machines with an Ultimate cartridge.


## [1.3.0] - 2026-03-28

### Added
- YLE TEKSTI-TV (Finland)
- Å and å character support for Swedish pages on Teksti-TV (pages 700-799).
- Subpage range limitation (currently only NOS Teletekst). For example: if a page has 5 subpages, the cursor-down key will no longer allow requests beyond subpage number 5. Most teletext services provide subpage count information, so support for additional services is expected in the future.
- PetsciiProxy commandline parameters: -p [listening port] -k [Yle Teksti-TV API-key]. Both parameters are optional. Use --help to display all available options.
- petsciiproxy-linux-64bit executable (amd64 architecture).

### Notes on Teksti-TV
- I wasn't aware, but the Finnish language (Suomi) is very intriguing.
- Check page 403 - the lighthouse has a real blinking light!
- Also worth mentioning is index page 670, which lists major European soccer leagues by country.
- They have some pages in English starting from page 190.
- Ex
- Some nice colourful pages: 811, 890-

### Note on Teletext64U
- With the growing number of teletext services, pressing 'S' to switch stations all the time is not the best way. I will look into implementing a list for quick selection.



## [1.2.3] - 2026-03-24

### Added
- *Flashing text* support added in Teletext64U. The green conceal indicator in the top row will also blink on and off now. 

### Notes on flashing and blinking text
On TEEFAX page 532/8 is a really cool subpage! Go check it out, you will find a really great and familiar recreated boot screen of a certain 8-bit computer. Some more (sub)pages to check out nice flashing effects (all TEEFAX): 411/2, 411/17, 411/20, 501/2, 510/4, 510/7, 510/23, 551/4, 794/3.


## [1.2.2] - 2026-03-23

### Added
- *Conceal* support added in Teletext64U. When a page has concealed (hidden) text it won't be shown until you press the 'C' key. It acts like a toggle switch. And how to know if a page contains concealed text? Normally you won't, but I created a special green graphic that will pop up in the top header row after the page number. Only TEEFAX has pages that make use of the conceal feature. Maybe CEEFAX has them too, but so far I couldn't find any.

### Fixed
- PetsciiProxy: CEEFAX page 101 suddenly had a OL,26,.. line in the TTI file resulting in a panic; all Ol's greater than 24 are ignored now.


## [1.2.1] - 2026-03-22

### PetsciiProxy minor update
- The headers on NOS-TT pages 703 and up are now displayed in double height again, like in the old days.


## [1.2.0] - 2026-03-21

### Added
- CEEFAX
- TEEFAX
- Double height character support

* Many thanks to Giancarlo for the suggestions below:
- Config utility: your favorite start up station and page can now be configured. 
- PetsciiProxy executables added for Linux 386 32 bit and Intel Mac

### Note
- Both CEEFAX and TEEFAX use the TTI Page file format. If you know any other teletext source that makes use of TTI it would be fairly easy to support it. So let me know, and I'll look into it.
- TEEFAX showed me I still have some work to do to achieve complete teletext compliancy. I have yet to implement conceal, flashing text, add support country specific characters and optimize and fix a few quirks. Stay tuned for further releases.


## [1.1.0] - 2026-03-10

### Added
- German ARD-TEXT aka *'Der Teletext im Ersten'*
- Press 'S' to switch (alternate) stations and show start page 100
- PetsciiProxy is rewritten in Go, which creates stand alone target executables for Windows, Mac and Linux. 

### Removed
- PetsciiProxy written in Python. Lot's of people had problems getting it up and running or having network security issues, or simply didn't want to give Python full network access (understandable). For me personally -being completely new to Go- I really like the Go language and it's features.

### Remarks ARD-TEXT
- It works almost 100%. There are some minor spacing situations to address. For example: At page 403 you will see famous people with their birth date's in yellow and below in white text a little biography. This block of text should be idented one space to the right.
- I had to fix the 3 rows on the top on each page (except page 100). The html pulled off some weird tricks that had to be corrected when parsing the data. This has to do with how teletext works. When you want to change colour for example, the control character needed to do this takes 1 position on screen and won't be visible. A control character will be replaced by a space on screen.
- Fast Text Links (those 4 coloured words on the bottom row): ARD-TEXT does not provide these (not online, nor on TV), so I made up then myself. They are always the same for every page. I could make this smarter in a future release to make them dynamic.


## [1.0.2] - 2026-03-07

### Added
Users reporting a black teletext screen at startup now have more information about what could be the problem:
- _Ultimate Command Interface_ detection added at startup; when not detected, the program instructs the user how to enable it.
- PetsciiProxy detection at startup.
- RunMeFirst.cfg. This config file enables the Command Interface and sets the CPU speed to 40Mhz. It's in the Teletext64U/target folder next to the .d64 image. 


## [1.0.1] - 2026-03-05

### Fixed
- Auto refresh timer was off by 3 seconds when running on 1Mhz, because of the time needed to display the teletext page. It now resets before displaying the page.


## [1.0.0] - 2026-03-04
- Initial release of Teletext64U.

### Purpose
- Get it tested by users on various Ultimate products with networking capabilities.