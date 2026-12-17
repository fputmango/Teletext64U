# **Teletext64U** users manual

## Teletext64U

| Key | Description |
| :--- | :--- |
|CLR HOME|Go to favorite start page |
|+ or =| Go to current page +1 / next page|
|-| Go to current page -1 / previous page|
|↑ or Q| Step back through visited pages|
|←| Go back to the WiC64 Portal (only supported in the standalone WiC64 PRG version)|
|, | Subpage up |
|. | Subpage down |
|£ | Enter a 2-digit subpage number (00..99) |
|Cursor keys or WASD | Quick Navgiation |
|RETURN or E | Select and go to pagenumber |
|R | Refresh Teletext page |
|P | Print Teletext page |
|Space | Hold/Continue auto rotating subpages |
|T | Toggle between bold/thin font |
|/ | Switch station forward |
|? | Switch station backward |
|M | Station select menu - Navigate: cursor left/right, up/down or type first letter for quick select; RETURN selects station |
|C | Shows/hides concealed text |
|U | Universal Translator (ON/OFF toggle) |
|F1 | Fastext red |
|F3 | Fastext green |
|F5 | Fastext yellow |
|F7 | Fastext cyan |
|F4 | Toggles Stopwatch ON/OFF |
|F8 | new: User's Guide as a Teletext service!|

## Mouse operation
| Action | Description |
| :--- | :--- |
|Left click page number or fastext link |Go to highlighted page |
|Left click at the utmost right side or bottom of the screen (without highlighting anything) |Subbpage down |
|Right click | Step back through visited pages (same as ↑ or Q keys) |
|Hover over top left mouse menu | Displays mouse menu |
|**Mouse menu icons** |  |
|M | Station select menu |
|- | Go to current page -1 / previous page |
|+ | Go to current page +1 / next page |
|∧ | Subpage up |
|v | Subpage down |

## Config utility
Note: This is a separate program, available only with the disk and D64 versions. The standalone WiC64 PRG version includes a built-in configuration screen.

With this program you configure:
- If you want to use the public petsciiproxy.nl server or run a local server.
- IP-address and port of the machine where PetsciiProxy is running.
- Auto refresh time. A teletext page will automatically be downloaded again after the set seconds.
- Cycle time. If a page consists of subpages, it will auto rotate through the subpages after the default or set seconds.
- Favorite station and page. This teletext service and page to be shown at startup. The CLR HOME key is bound to your favorite start page.

| Key | Description |
| :--- | :--- |
|UP | Navigate up with CRSR up key |
|DN | Navigate down with CRSR down key |
|RETURN | Edit / change the value of the selected item |
|F1 | Save config to disk |
|F3 | Exit the program |

## PetsciiProxy 
Using the public petsciiproxy.nl server is the default setting. But if you do want to run an instance of PetsciiProxy yourself, you could. Run it on a PC (Windows/Mac/Linux), NAS or RaspberryPi. It acts as a bridge between the internet and your C64 running Teletext64U. The default listening port is 8080. You can change the port by starting PetsciiProxy with a command line parameter. There is also an option to use your personal key for Yle Teksti-TV (Teletext from Finland). Start the program with --help for all parameter options.
