// Viewer-request function of the app. and admin. distributions.
//
// - /api/*: sets X-Menuly-Viewer-Host (overwriting the viewer's value); the
//   API applies its per-route-group Host validation to it (doc 03 §4 item 3d).
// - Single-page app: paths without a file extension load /index.html.
function handler(event) {
  var request = event.request;
  delete request.headers["x-menuly-viewer-host"];
  if (request.uri.indexOf("/api/") === 0) {
    var host = (request.headers.host ? request.headers.host.value : "").toLowerCase();
    request.headers["x-menuly-viewer-host"] = { value: host };
    return request;
  }
  if (request.uri.indexOf("/errors/") === 0) {
    return request;
  }
  var last = request.uri.substring(request.uri.lastIndexOf("/") + 1);
  if (last.indexOf(".") <= 0) {
    request.uri = "/index.html";
  }
  return request;
}
