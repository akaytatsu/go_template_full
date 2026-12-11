/*
 * webauthn.js — JavaScript das cerimônias WebAuthn, que não têm equivalente em
 * formulário HTML. Servido same-origin, sem inline: compatível com a CSP
 * estrita.
 */
(function () {
  "use strict";

  function csrfToken() {
    var meta = document.querySelector('meta[name="csrf-token"]');
    return meta ? meta.getAttribute("content") || "" : "";
  }

  function base64urlToBuffer(value) {
    if (value instanceof ArrayBuffer) {
      return value;
    }

    var base64 = String(value).replace(/-/g, "+").replace(/_/g, "/");
    while (base64.length % 4 !== 0) {
      base64 += "=";
    }

    var binary = atob(base64);
    var bytes = new Uint8Array(binary.length);
    for (var i = 0; i < binary.length; i += 1) {
      bytes[i] = binary.charCodeAt(i);
    }

    return bytes.buffer;
  }

  function bufferToBase64url(buffer) {
    var bytes = new Uint8Array(buffer);
    var binary = "";
    for (var i = 0; i < bytes.length; i += 1) {
      binary += String.fromCharCode(bytes[i]);
    }

    return btoa(binary).replace(/\+/g, "-").replace(/\//g, "_").replace(/=+$/, "");
  }

  function postJSON(url, body) {
    return fetch(url, {
      method: "POST",
      credentials: "same-origin",
      headers: {
        "Content-Type": "application/json",
        "Accept": "application/json",
        "X-CSRF-Token": csrfToken()
      },
      body: JSON.stringify(body || {})
    }).then(function (response) {
      return response.json().catch(function () {
        return {};
      }).then(function (data) {
        if (!response.ok) {
          var error = new Error((data && data.error) || "Não foi possível concluir a operação.");
          error.status = response.status;
          throw error;
        }

        return data || {};
      });
    });
  }

  function parseCreationOptions(publicKey) {
    if (typeof PublicKeyCredential.parseCreationOptionsFromJSON === "function") {
      return PublicKeyCredential.parseCreationOptionsFromJSON(publicKey);
    }

    publicKey.challenge = base64urlToBuffer(publicKey.challenge);
    if (publicKey.user && publicKey.user.id) {
      publicKey.user.id = base64urlToBuffer(publicKey.user.id);
    }
    if (publicKey.excludeCredentials) {
      publicKey.excludeCredentials = publicKey.excludeCredentials.map(function (descriptor) {
        return Object.assign({}, descriptor, { id: base64urlToBuffer(descriptor.id) });
      });
    }

    return publicKey;
  }

  function parseRequestOptions(publicKey) {
    if (typeof PublicKeyCredential.parseRequestOptionsFromJSON === "function") {
      return PublicKeyCredential.parseRequestOptionsFromJSON(publicKey);
    }

    publicKey.challenge = base64urlToBuffer(publicKey.challenge);
    if (publicKey.allowCredentials) {
      publicKey.allowCredentials = publicKey.allowCredentials.map(function (descriptor) {
        return Object.assign({}, descriptor, { id: base64urlToBuffer(descriptor.id) });
      });
    }

    return publicKey;
  }

  function serializeCredential(credential) {
    if (typeof credential.toJSON === "function") {
      return credential.toJSON();
    }

    var response = credential.response;
    var serialized = {
      id: credential.id,
      rawId: bufferToBase64url(credential.rawId),
      type: credential.type,
      response: {
        clientDataJSON: bufferToBase64url(response.clientDataJSON)
      }
    };

    if (response.attestationObject) {
      serialized.response.attestationObject = bufferToBase64url(response.attestationObject);
    }
    if (response.authenticatorData) {
      serialized.response.authenticatorData = bufferToBase64url(response.authenticatorData);
    }
    if (response.signature) {
      serialized.response.signature = bufferToBase64url(response.signature);
    }
    if (response.userHandle) {
      serialized.response.userHandle = bufferToBase64url(response.userHandle);
    }

    return serialized;
  }

  function errorScope(button) {
    var scope = button.closest("[data-webauthn-error-scope]");
    return (scope || button.parentElement || document).querySelector("[data-webauthn-error]");
  }

  function showError(button, message) {
    var box = errorScope(button);
    if (!box) {
      return;
    }

    box.textContent = message;
    box.hidden = false;
  }

  function clearError(button) {
    var box = errorScope(button);
    if (!box) {
      return;
    }

    box.textContent = "";
    box.hidden = true;
  }

  function friendlyError(error, flow) {
    if (error && error.name === "NotAllowedError") {
      // No login sem senha, o navegador devolve o mesmo erro quando não há
      // nenhuma passkey deste site no aparelho (comum no iPhone quando a
      // passkey do Mac não está no Keychain do iCloud).
      if (flow === "login") {
        return "Nenhuma passkey deste site neste aparelho, ou a operação foi cancelada. " +
          "Entre com e-mail e senha e cadastre uma passkey neste aparelho em Segurança.";
      }

      return "Operação cancelada ou tempo esgotado. Tente novamente.";
    }
    if (error && error.name === "InvalidStateError") {
      return "Esta chave já está cadastrada neste dispositivo.";
    }
    if (error && error.name === "SecurityError") {
      return "Este domínio não é válido para WebAuthn. Use localhost ou HTTPS.";
    }

    return (error && error.message) || "Não foi possível concluir a operação.";
  }

  function finishURL(button) {
    var url = button.getAttribute("data-finish-url");
    var next = button.getAttribute("data-next");

    if (next) {
      url += (url.indexOf("?") === -1 ? "?" : "&") + "next=" + encodeURIComponent(next);
    }

    return url;
  }

  function runFlow(button, flow) {
    clearError(button);
    button.disabled = true;

    var begin = postJSON(button.getAttribute("data-begin-url"), {});

    begin.then(function (options) {
      if (!options || !options.publicKey) {
        throw new Error("Resposta inválida do servidor.");
      }

      if (flow === "register") {
        return navigator.credentials.create({ publicKey: parseCreationOptions(options.publicKey) });
      }

      return navigator.credentials.get({ publicKey: parseRequestOptions(options.publicKey) });
    }).then(function (credential) {
      if (!credential) {
        throw new Error("Nenhuma credencial foi devolvida.");
      }

      return postJSON(finishURL(button), serializeCredential(credential));
    }).then(function (result) {
      window.location.assign((result && result.redirect) || "/dashboard");
    }).catch(function (error) {
      showError(button, friendlyError(error, flow));
    }).finally(function () {
      button.disabled = false;
    });
  }

  function disable(button, message) {
    button.disabled = true;
    showError(button, message);
  }

  function init() {
    var loginButton = document.getElementById("webauthn-login");
    var flowButtons = Array.prototype.slice.call(document.querySelectorAll("[data-webauthn-flow]"));

    if (!loginButton && flowButtons.length === 0) {
      return;
    }

    if (!window.PublicKeyCredential || !navigator.credentials) {
      var unsupported = "Este navegador não suporta WebAuthn. Use o aplicativo autenticador.";
      if (loginButton) {
        disable(loginButton, unsupported);
      }
      flowButtons.forEach(function (button) {
        disable(button, unsupported);
      });

      return;
    }

    if (loginButton) {
      loginButton.addEventListener("click", function () {
        runFlow(loginButton, "login");
      });
    }

    flowButtons.forEach(function (button) {
      button.addEventListener("click", function () {
        runFlow(button, button.getAttribute("data-webauthn-flow"));
      });
    });
  }

  init();
})();
