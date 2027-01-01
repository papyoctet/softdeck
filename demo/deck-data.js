var DEMO_DECK={
 "cols": 8,
 "rows": 4,
 "theme": "nuit",
 "idle": 10,
 "pages": [
  {
   "id": "accueil",
   "name": "Accueil",
   "keys": [
    {
     "id": "a42b6a1c",
     "label": "Volume −",
     "icon": "volume-1",
     "color": "#4d8dff",
     "action": {
      "type": "volume",
      "amount": -4
     }
    },
    {
     "id": "fef90729",
     "label": "Volume +",
     "icon": "volume-2",
     "color": "#4d8dff",
     "action": {
      "type": "volume",
      "amount": 4
     }
    },
    {
     "id": "63102729",
     "label": "Son",
     "icon": "volume-2",
     "color": "#4d8dff",
     "action": {
      "type": "mute"
     }
    },
    {
     "id": "f7dd3118",
     "label": "Micro",
     "icon": "mic",
     "color": "#2fd27a",
     "action": {
      "type": "mic"
     }
    },
    {
     "id": "b31e305f",
     "label": "Précédent",
     "icon": "skip-back",
     "color": "#2fc6e8",
     "action": {
      "type": "media",
      "value": "prev"
     }
    },
    {
     "id": "4a59e707",
     "label": "Lecture",
     "icon": "play",
     "color": "#2fc6e8",
     "action": {
      "type": "media",
      "value": "play"
     }
    },
    {
     "id": "4ade378f",
     "label": "Suivant",
     "icon": "skip-forward",
     "color": "#2fc6e8",
     "action": {
      "type": "media",
      "value": "next"
     }
    },
    {
     "id": "390562e0",
     "label": "Capture",
     "icon": "scissors",
     "color": "#ffb02e",
     "action": {
      "type": "keys",
      "value": "win+shift+s"
     }
    },
    {
     "id": "dc6ff2b9",
     "label": "Discord",
     "icon": "si:discord",
     "color": "#6f7bff",
     "action": {
      "type": "app",
      "value": "Discord",
      "proc": "Discord.exe"
     }
    },
    {
     "id": "4752eaae",
     "label": "Spotify",
     "icon": "si:spotify",
     "color": "#1ed760",
     "action": {
      "type": "app",
      "value": "Spotify",
      "proc": "Spotify.exe"
     }
    },
    {
     "id": "0d6f4795",
     "label": "Opera",
     "icon": "si:opera",
     "color": "#ff3b4e",
     "action": {
      "type": "app",
      "value": "Opera",
      "proc": "opera.exe"
     }
    },
    {
     "id": "b3ea1b9d",
     "label": "Claude",
     "icon": "si:claude",
     "color": "#e08763",
     "action": {
      "type": "app",
      "value": "Claude",
      "proc": "claude.exe"
     }
    },
    {
     "id": "ab8bbb4c",
     "label": "OBS Studio",
     "icon": "si:obsstudio",
     "color": "#e9eef7",
     "action": {
      "type": "app",
      "value": "OBS Studio",
      "proc": "obs64.exe"
     }
    },
    {
     "id": "cc3ff75c",
     "label": "YouTube",
     "icon": "si:youtube",
     "color": "#ff5468",
     "action": {
      "type": "url",
      "value": "https://www.youtube.com"
     }
    },
    {
     "id": "b45ddefa",
     "label": "Twitch",
     "icon": "si:twitch",
     "color": "#9a7bff",
     "action": {
      "type": "url",
      "value": "https://www.twitch.tv"
     }
    },
    {
     "id": "b2846723",
     "label": "Steam",
     "icon": "si:steam",
     "color": "#7fb8ea",
     "action": {
      "type": "app",
      "value": "Steam",
      "proc": "steamwebhelper.exe"
     }
    },
    {
     "id": "2385f0ce",
     "label": "Copier",
     "icon": "copy",
     "color": "#8fa3c4",
     "action": {
      "type": "keys",
      "value": "ctrl+c"
     }
    },
    {
     "id": "ab310ecb",
     "label": "Coller",
     "icon": "clipboard-paste",
     "color": "#8fa3c4",
     "action": {
      "type": "keys",
      "value": "ctrl+v"
     }
    },
    {
     "id": "c660abb2",
     "label": "Couper",
     "icon": "scissors-line-dashed",
     "color": "#8fa3c4",
     "action": {
      "type": "keys",
      "value": "ctrl+x"
     }
    },
    {
     "id": "c2073bd5",
     "label": "Annuler",
     "icon": "undo-2",
     "color": "#8fa3c4",
     "action": {
      "type": "keys",
      "value": "ctrl+z"
     }
    },
    {
     "id": "c315d40e",
     "label": "Rétablir",
     "icon": "redo-2",
     "color": "#8fa3c4",
     "action": {
      "type": "keys",
      "value": "ctrl+y"
     }
    },
    {
     "id": "0b8ca2ad",
     "label": "Tout",
     "icon": "text-select",
     "color": "#8fa3c4",
     "action": {
      "type": "keys",
      "value": "ctrl+a"
     }
    },
    {
     "id": "bc65b442",
     "label": "Chercher",
     "icon": "search",
     "color": "#8fa3c4",
     "action": {
      "type": "keys",
      "value": "ctrl+f"
     }
    },
    {
     "id": "c7df150f",
     "label": "Enregistrer",
     "icon": "save",
     "color": "#8fa3c4",
     "action": {
      "type": "keys",
      "value": "ctrl+s"
     }
    },
    {
     "id": "516298fc",
     "label": "Bureau",
     "icon": "monitor",
     "color": "#9a7bff",
     "action": {
      "type": "keys",
      "value": "win+d"
     }
    },
    {
     "id": "dd0e9d06",
     "label": "Fenêtres",
     "icon": "layout-grid",
     "color": "#9a7bff",
     "action": {
      "type": "keys",
      "value": "win+tab"
     }
    },
    {
     "id": "9e870b3d",
     "label": "Bureau ←",
     "icon": "panel-left-close",
     "color": "#9a7bff",
     "action": {
      "type": "keys",
      "value": "ctrl+win+left"
     }
    },
    {
     "id": "da89f64f",
     "label": "Bureau →",
     "icon": "panel-right-close",
     "color": "#9a7bff",
     "action": {
      "type": "keys",
      "value": "ctrl+win+right"
     }
    },
    {
     "id": "3951dd9d",
     "label": "Dossiers",
     "icon": "folder-open",
     "color": "#ffb02e",
     "action": {
      "type": "keys",
      "value": "win+e"
     }
    },
    {
     "id": "6c1ab73b",
     "label": "Tâches",
     "icon": "activity",
     "color": "#ffb02e",
     "action": {
      "type": "keys",
      "value": "ctrl+shift+esc"
     }
    },
    {
     "id": "eedf87c8",
     "label": "Verrouiller",
     "icon": "lock",
     "color": "#ff5468",
     "action": {
      "type": "lock"
     }
    },
    {
     "id": "91a6c68d",
     "label": "Mode avion",
     "icon": "plane",
     "color": "#ff5468",
     "action": {
      "type": "airplane"
     }
    }
   ]
  },
  {
   "id": "pc",
   "name": "PC et son",
   "keys": [
    {
     "id": "f967c849",
     "label": "Spotify",
     "icon": "si:spotify",
     "color": "#1ed760",
     "w": 2,
     "h": 2,
     "action": {
      "type": "music"
     }
    },
    null,
    {
     "id": "463f9d8c",
     "label": "CPU",
     "icon": "cpu",
     "color": "#4d8dff",
     "w": 2,
     "h": 2,
     "action": {
      "type": "stat",
      "value": "cpu"
     }
    },
    null,
    {
     "id": "4a5982e4",
     "label": "GPU",
     "icon": "monitor",
     "color": "#2fd27a",
     "w": 2,
     "h": 2,
     "action": {
      "type": "stat",
      "value": "gpu"
     }
    },
    null,
    {
     "id": "afac5a21",
     "label": "RAM",
     "icon": "layers",
     "color": "#9a7bff",
     "w": 2,
     "h": 1,
     "action": {
      "type": "stat",
      "value": "ram"
     }
    },
    null,
    null,
    null,
    null,
    null,
    null,
    null,
    {
     "id": "2ed04650",
     "label": "Réseau",
     "icon": "wifi",
     "color": "#2fc6e8",
     "w": 2,
     "h": 1,
     "action": {
      "type": "stat",
      "value": "net"
     }
    },
    null,
    {
     "id": "edd1780f",
     "label": "Discord / Jeux",
     "icon": "headphones",
     "color": "#6f7bff",
     "w": 6,
     "h": 1,
     "action": {
      "type": "mix",
      "value": "Discord"
     }
    },
    null,
    null,
    null,
    null,
    null,
    {
     "id": "73cb7637",
     "label": "Disques",
     "icon": "hard-drive",
     "color": "#ffb02e",
     "w": 2,
     "h": 1,
     "action": {
      "type": "stat",
      "value": "disk"
     }
    },
    null,
    {
     "id": "d0bea8e6",
     "label": "Volume",
     "icon": "volume-2",
     "color": "#4d8dff",
     "w": 4,
     "h": 1,
     "action": {
      "type": "level"
     }
    },
    null,
    null,
    null,
    {
     "id": "738c6d3a",
     "label": "Son",
     "icon": "volume-2",
     "color": "#4d8dff",
     "action": {
      "type": "mute"
     }
    },
    {
     "id": "6e3c6fbb",
     "label": "Micro",
     "icon": "mic",
     "color": "#2fd27a",
     "action": {
      "type": "mic"
     }
    },
    {
     "id": "15182dd9",
     "label": "Lecture",
     "icon": "play",
     "color": "#2fc6e8",
     "action": {
      "type": "media",
      "value": "play"
     }
    },
    {
     "id": "919f0dc0",
     "label": "Touches",
     "icon": "layout-grid",
     "color": "#9a7bff",
     "action": {
      "type": "page",
      "value": "accueil"
     }
    }
   ]
  }
 ],
 "imgs": {}
};
