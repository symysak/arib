
"use strict";

import { store } from "./store.js";
import * as link from "./panes/link.js";
import * as stations from "./panes/stations.js";
import * as trains from "./panes/trains.js";
import * as audio from "./panes/audio.js";
import * as calls from "./panes/calls.js";
import * as msgs from "./panes/msgs.js";
import * as constellation from "./panes/constellation.js";
import * as recordings from "./panes/recordings.js";
import * as log from "./panes/log.js";
import * as settings from "./panes/settings.js";

for (const pane of [link, stations, trains, audio, calls, msgs, constellation, recordings, log, settings]) {
  try { pane.init(store); } catch (e) { console.error("pane init", e); }
}

store.connect();
