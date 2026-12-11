"use strict";

import { store } from "./store.js";
import "./std28.js";
import * as head from "./panes/head.js";
import * as band from "./panes/band.js";
import * as matrix from "./panes/matrix.js";
import * as calls from "./panes/calls.js";
import * as player from "./panes/player.js";
import * as detail from "./panes/detail.js";
import * as cs from "./panes/cs.js";
import * as log from "./panes/log.js";

store.setShowAll(true);

for (const pane of [head, band, matrix, calls, player, detail, cs, log]) {
  try { pane.init(store); } catch (e) { console.error("pane init", e); }
}

store.connect();
