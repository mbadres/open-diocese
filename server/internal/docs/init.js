// Kept in a separate file so the Content-Security-Policy needs no inline scripts.
Scalar.createApiReference('#app', {
  url: 'openapi.yaml', // relative to this page; served by docs.Register
  withDefaultFonts: false, // do not load fonts from fonts.scalar.com
  hideClientButton: true, // no link to the hosted Scalar client
  showDeveloperTools: 'never', // hide the Scalar cloud toolbar (SDK, deploy, share)
  agent: { disabled: true }, // hide the "Ask AI" button (would talk to Scalar's servers)
})
