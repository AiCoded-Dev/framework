# E-DATA-002: a new data class (no longer reported)

This note is no longer reported. It noted a source in `data:` of the permission list, `aicoded.yaml`, that listed a class of data the app's permission list did not have before. Classes in the permission list now decide nothing: your security admin sets the class of each outside source in the console, and `aicoded check` notes every `classes` it finds (E-MAN-026). A new source still shows as a change in the change record and on the approval card.

**Fix:** nothing: remove `classes` from `data` in `aicoded.yaml`, as the note E-MAN-026 says
