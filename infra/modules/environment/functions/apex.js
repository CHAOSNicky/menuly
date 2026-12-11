// Viewer-request function of the apex distribution (<env domain>): main
// website and permanent QR links (D-03, D-54; design §5.4).
//
// - /q/{code}: rejects codes outside the code alphabet, strips a trailing
//   slash and any query string, sets X-Menuly-Viewer-Host (overwriting the
//   viewer's value). The alphabet is provisional until QR codes are built
//   (T12, design A10/A11).
// - Static site: "/" and extensionless paths map to index.html.
var CODE = /^[A-Za-z0-9_-]{1,32}$/;

function handler(event) {
  var request = event.request;
  var host = (request.headers.host ? request.headers.host.value : "").toLowerCase();
  delete request.headers["x-menuly-viewer-host"];

  if (request.uri.indexOf("/q/") === 0) {
    var code = request.uri.substring(3);
    if (code.length > 0 && code.charAt(code.length - 1) === "/") {
      code = code.substring(0, code.length - 1);
    }
    if (!CODE.test(code)) {
      return { statusCode: 404, statusDescription: "Not Found" };
    }
    request.uri = "/q/" + code;
    request.querystring = {};
    request.headers["x-menuly-viewer-host"] = { value: host };
    return request;
  }
  if (request.uri.indexOf("/errors/") === 0) {
    return request;
  }
  if (request.uri.charAt(request.uri.length - 1) === "/") {
    request.uri += "index.html";
  } else {
    var last = request.uri.substring(request.uri.lastIndexOf("/") + 1);
    if (last.indexOf(".") <= 0) {
      request.uri += "/index.html";
    }
  }
  return request;
}
