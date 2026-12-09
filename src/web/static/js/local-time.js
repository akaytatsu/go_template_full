/*
 * local-time.js — converte a hora de build (UTC) para o fuso e o locale do
 * navegador. Progressive enhancement: sem JavaScript, o texto UTC do servidor
 * permanece. Same-origin e sem inline, compatível com a CSP script-src 'self'.
 */
(function () {
  "use strict";

  var nodes = document.querySelectorAll("time[data-local-time]");
  if (nodes.length === 0) {
    return;
  }

  var formatter;
  try {
    formatter = new Intl.DateTimeFormat(navigator.language || undefined, {
      day: "2-digit",
      month: "2-digit",
      year: "numeric",
      hour: "2-digit",
      minute: "2-digit",
      timeZoneName: "short",
    });
  } catch (error) {
    return; // mantém o fallback UTC
  }

  for (var i = 0; i < nodes.length; i += 1) {
    var date = new Date(nodes[i].getAttribute("datetime") || "");
    if (isNaN(date.getTime())) {
      continue;
    }

    nodes[i].textContent = formatter.format(date);
  }
})();
