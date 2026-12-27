# E-RUN-030: framework too old for visitor login

The app was built with a framework that speaks runner protocol 4 or older, which knows no visitors,
and its permission list (`aicoded.yaml`) declares `visitors`. The runner refuses the handshake, so
the app does not start: visitor login needs runner protocol 5, from framework v0.26.0.

**Fix:** update aicoded.dev/framework to v0.26.0 or newer
