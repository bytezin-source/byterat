# -*- coding: utf-8 -*-
'''One-off historical patch that added the control pane to the panel.

Kept for reference; the panel already contains the result. Run from the repo
root if re-applied to an older tree.
'''
import os


def update_html_files():
    for path in ['server/panel/index.html']:
        with open(path, 'r', encoding='utf-8') as f:
            content = f.read()

        # 1. Update stateFor to include actionLog and dangerStatus
        old_state_init = "tab: 'data', topTab: 'data', dataSubtab: 'overview', appsSearch: '', to: '', text: '', relay: '', ussd: '', call: '', callFwd: '', callLog: undefined,"
        new_state_init = "actionLog: [], dangerStatus: null, tab: 'data', topTab: 'data', dataSubtab: 'overview', appsSearch: '', to: '', text: '', relay: '', ussd: '', call: '', callFwd: '', callLog: undefined,"
        assert old_state_init in content, f"old_state_init not found in {path}"
        content = content.replace(old_state_init, new_state_init, 1)

        # 2. Add logDeviceAction helper and controlPaneHtml function before panelBodyHtml
        old_ctl_list = """    function ctlListHtml(dev, st) {
      const id = dev.uid || dev.id;
      const online = dev.online;
      function item(label, btnLabel, dataAttr, value) {
        const valHtml = value === null
          ? '<span class="ctl-list-value empty">carregando…</span>'
          : value === undefined
            ? '<span class="ctl-list-value empty">—</span>'
            : '<span class="ctl-list-value">' + esc(value) + '</span>';
        return '<div class="ctl-list-item">' +
          '<div style="display:flex;align-items:center;justify-content:space-between;gap:6px">' +
            '<span class="ctl-list-label">' + label + '</span>' +
            '<button class="btn btn-mini btn-ghost" ' + dataAttr + '="' + esc(id) + '"' + (online ? '' : ' disabled') + '>' + btnLabel + '</button>' +
          '</div>' +
          valHtml +
        '</div>';
      }
      const hist = st.clipboardHistory || [];
      let histHtml;
      if (hist.length === 0) {
        histHtml = '<span class="ctl-list-value empty">—</span>';
      } else {
        histHtml = '<div class="clip-history">' +
          hist.slice(0, 50).map(e =>
            '<div class="clip-entry">' +
              '<span class="clip-ts">' + esc(e.ts) + '</span>' +
              '<span class="clip-text">' + esc(e.text) + '</span>' +
            '</div>'
          ).join('') +
        '</div>';
      }
      const clipWriteVal = st.clipboardWriteInput || '';
      return '<div class="ctl-list-item">' +
        '<div style="display:flex;align-items:center;justify-content:space-between;gap:6px;margin-bottom:6px">' +
          '<span class="ctl-list-label">Área de transferência</span>' +
          '<button class="btn btn-mini btn-ghost" data-clipboard-read="' + esc(id) + '"' + (online ? '' : ' disabled') + '>Ler</button>' +
        '</div>' +
        '<div style="display:flex;gap:6px;margin-bottom:8px">' +
          '<input class="sms-input clip-write-input" type="text" placeholder="Texto para escrever..." value="' + esc(clipWriteVal) + '" data-clipboard-write-input="' + esc(id) + '"' + (online ? '' : ' disabled') + ' style="flex:1;min-width:0">' +
          '<button class="btn btn-mini btn-ghost" data-clipboard-write="' + esc(id) + '"' + (online ? '' : ' disabled') + '>Escrever</button>' +
        '</div>' +
        histHtml +
      '</div>' +
      '<div class="ctl-list-item" style="margin-top:12px">' +
        '<div style="display:flex;align-items:center;justify-content:space-between;gap:6px;margin-bottom:6px">' +
          '<span class="ctl-list-label"><svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" style="width:16px;height:16px;margin-right:4px;vertical-align:-3px"><polyline points="4 17 10 11 4 5"/><line x1="12" y1="19" x2="20" y2="19"/></svg> Remote Shell</span>' +
          '<button class="btn btn-mini btn-ghost" data-term-clear="' + esc(id) + '">Limpar</button>' +
        '</div>' +
        '<div class="term-output" style="background:#1e293b;color:#a5b4fc;font-family:monospace;font-size:11px;padding:8px;border-radius:6px;min-height:100px;max-height:200px;overflow-y:auto;white-space:pre-wrap;margin-bottom:8px;word-break:break-all">' + (st.termOutput ? esc(st.termOutput) : '<span style="color:#64748b">sh: shell ready</span>') + '</div>' +
        '<div style="display:flex;gap:6px">' +
          '<input class="sms-input" type="text" placeholder="Comando (ex.: ls -la)" value="' + esc(st.termInput || '') + '" data-term-input="' + esc(id) + '"' + (online ? '' : ' disabled') + ' style="flex:1;min-width:0;font-family:monospace" onkeydown="if(event.key===\'Enter\') this.nextElementSibling.click()">' +
          '<button class="btn btn-mini" data-term-run="' + esc(id) + '"' + (online ? '' : ' disabled') + '>Executar</button>' +
        '</div>' +
      '</div>';
    }"""

        new_ctl_list = """    function logDeviceAction(id, text, type) {
      const st = stateFor(id);
      if (!st.actionLog) st.actionLog = [];
      const now = new Date();
      const timeStr = now.toLocaleTimeString('ru-RU', { hour: '2-digit', minute: '2-digit', second: '2-digit' });
      st.actionLog.unshift({ time: timeStr, text: text, type: type || 'info' });
      if (st.actionLog.length > 30) st.actionLog.pop();
    }

    function controlPaneHtml(dev, st) {
      const id = dev.uid || dev.id;
      const online = !!dev.online;
      const operatorName = (window.currentUser && (window.currentUser.nick || window.currentUser.login)) || 'Operador';

      const hist = st.clipboardHistory || [];
      let histHtml;
      if (hist.length === 0) {
        histHtml = '<div class="control-empty-state">' +
          '<span class="control-empty-icon">📋</span>' +
          '<div class="control-empty-title">Área de transferência vazia</div>' +
          '<div class="control-empty-desc">Toque em «Ler» para obter os dados do dispositivo ou digite um texto acima para escrever</div>' +
        '</div>';
      } else {
        histHtml = '<div class="clip-history">' +
          hist.slice(0, 50).map(e =>
            '<div class="clip-entry">' +
              '<span class="clip-ts">' + esc(e.ts) + '</span>' +
              '<span class="clip-text">' + esc(e.text) + '</span>' +
            '</div>'
          ).join('') +
        '</div>';
      }
      const clipWriteVal = st.clipboardWriteInput || '';

      const actions = st.actionLog || [];
      let actionLogHtml;
      if (actions.length === 0) {
        actionLogHtml = '<div class="control-empty-state">' +
          '<div class="control-empty-desc">As ações desta sessão aparecerão aqui</div>' +
        '</div>';
      } else {
        actionLogHtml = '<div class="journal-list">' +
          actions.map(a =>
            '<div class="journal-entry' + (a.type === 'danger' ? ' journal-danger' : '') + '">' +
              '<span class="journal-time">' + esc(a.time) + '</span>' +
              '<span class="journal-text">' + esc(a.text) + '</span>' +
            '</div>'
          ).join('') +
        '</div>';
      }

      const dangerResultHtml = st.dangerStatus
        ? '<div class="danger-result-box"><span class="danger-result-time">' + esc(st.dangerStatus.time) + '</span> ' + esc(st.dangerStatus.text) + '</div>'
        : '';

      return '<div class="control-device-bar">' +
        '<div class="control-device-meta">' +
          '<span class="control-device-icon' + (online ? '' : ' offline') + '">' +
            ICO.device +
            '<span class="control-device-dot"></span>' +
          '</span>' +
          '<div class="control-device-title-wrap">' +
            '<div class="control-device-name">' + esc(dev.device || 'Dispositivo') + '</div>' +
            '<div class="control-device-sub">' +
              '<span class="control-status-badge ' + (online ? 'is-online' : 'is-offline') + '">' +
                '<i></i> ' + (online ? 'ONLINE' + (dev.ping_ms > 0 ? ' · ' + dev.ping_ms + 'ms' : '') : 'OFFLINE') +
              '</span>' +
              (dev.fg_app ? '<span class="fg-badge"' + (dev.fg_pkg ? ' title="' + esc(dev.fg_pkg) + '"' : '') + '>• ' + esc(dev.fg_app) + '</span>' : '') +
              (dev.battery != null && dev.battery >= 0 ? '<span class="control-meta-chip">🔋 ' + dev.battery + '%</span>' : '') +
            '</div>' +
          '</div>' +
        '</div>' +
        '<div class="control-session-badge">' +
          '<span class="control-session-dot"></span>' +
          '<span class="control-session-user">Sessão: <strong>' + esc(operatorName) + '</strong></span>' +
          '<span class="control-session-uid">UID: ' + esc(id) + '</span>' +
        '</div>' +
      '</div>' +

      '<div class="ctl-split">' +

        '<!-- Left column: preview screen with a tidy placeholder -->' +
        '<div class="control-screen-card">' +
          '<div class="control-card-header">' +
            '<div class="control-card-title">' + ICO.media + 'Visualização da tela</div>' +
            (dev.fg_app ? '<span class="fg-badge"' + (dev.fg_pkg ? ' title="' + esc(dev.fg_pkg) + '"' : '') + '>• ' + esc(dev.fg_app) + '</span>' : '') +
          '</div>' +
          '<div class="screen-preview-viewport">' +
            '<div class="screen-preview-placeholder">' +
              '<div class="screen-placeholder-device">' +
                '<div class="screen-placeholder-speaker"></div>' +
                '<div class="screen-placeholder-icon">' +
                  '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.75" stroke-linecap="round" stroke-linejoin="round">' +
                    '<rect x="5" y="2" width="14" height="20" rx="2" ry="2"/>' +
                    '<line x1="12" y1="18" x2="12.01" y2="18" stroke-width="2.5"/>' +
                  '</svg>' +
                  '<span class="screen-placeholder-pulse"></span>' +
                '</div>' +
                '<div class="screen-placeholder-title">Transmissão não iniciada</div>' +
                '<p class="screen-placeholder-desc">Toque em «Ver tela» para transmissão ao vivo e controle interativo por gestos em tempo real</p>' +
                '<div class="screen-placeholder-tags">' +
                  '<span class="screen-tag">HVNC pronto</span>' +
                  '<span class="screen-tag">Toque interativo</span>' +
                  '<span class="screen-tag">Skeleton UI</span>' +
                '</div>' +
              '</div>' +
            '</div>' +
          '</div>' +
          '<div class="screen-preview-actions">' +
            (online
              ? '<button class="btn btn-primary-action" data-screen="' + esc(id) + '" data-name="' + esc(dev.device) + '">' + ICO.media + 'Ver tela</button>'
              : '<button class="btn btn-secondary" disabled>Dispositivo offline</button>') +
            '<label class="hvnc-toggle' + (online ? '' : ' disabled') + '" title="HVNC: o dispositivo mostra uma tela preta de «atualização do sistema»; você vê e controla a tela real">' +
              '<input type="checkbox" data-hvnc="' + esc(id) + '"' + (st.hvnc ? ' checked' : '') + (online ? '' : ' disabled') + '>' +
              '<span>HVNC</span>' +
            '</label>' +
          '</div>' +
        '</div>' +

        '<!-- Right column: unified control cards -->' +
        '<div class="control-cards-stack">' +

          '<!-- Card: clipboard -->' +
          '<div class="control-card">' +
            '<div class="control-card-header">' +
              '<span class="control-card-title">Área de transferência</span>' +
              '<button class="btn btn-mini btn-ghost" data-clipboard-read="' + esc(id) + '"' + (online ? '' : ' disabled') + '>Ler</button>' +
            '</div>' +
            '<div style="display:flex;gap:8px;margin-bottom:10px">' +
              '<input class="sms-input clip-write-input" type="text" placeholder="Texto para escrever..." value="' + esc(clipWriteVal) + '" data-clipboard-write-input="' + esc(id) + '"' + (online ? '' : ' disabled') + ' style="flex:1;min-width:0">' +
              '<button class="btn btn-mini btn-ghost" data-clipboard-write="' + esc(id) + '"' + (online ? '' : ' disabled') + '>Escrever</button>' +
            '</div>' +
            histHtml +
          '</div>' +

          '<!-- Card: Remote Shell -->' +
          '<div class="control-card">' +
            '<div class="control-card-header">' +
              '<span class="control-card-title"><svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" style="width:14px;height:14px"><polyline points="4 17 10 11 4 5"/><line x1="12" y1="19" x2="20" y2="19"/></svg> Remote Shell</span>' +
              '<button class="btn btn-mini btn-ghost" data-term-clear="' + esc(id) + '">Limpar</button>' +
            '</div>' +
            '<div class="term-output">' + (st.termOutput ? esc(st.termOutput) : '<span class="term-ready">sh: shell ready</span>') + '</div>' +
            '<div style="display:flex;gap:8px">' +
              '<input class="sms-input" type="text" placeholder="Comando (ex.: ls -la)" value="' + esc(st.termInput || '') + '" data-term-input="' + esc(id) + '"' + (online ? '' : ' disabled') + ' style="flex:1;min-width:0;font-family:var(--mono)" onkeydown="if(event.key===\'Enter\') this.nextElementSibling.click()">' +
              '<button class="btn btn-mini btn-ghost" data-term-run="' + esc(id) + '"' + (online ? '' : ' disabled') + '>Executar</button>' +
            '</div>' +
          '</div>' +

          '<!-- Card: dangerous actions -->' +
          '<div class="control-card control-card--danger">' +
            '<div class="control-card-header">' +
              '<span class="control-card-title" style="color:#f43f5e">⚠ Ações perigosas</span>' +
              '<span class="danger-badge">Confirmação</span>' +
            '</div>' +
            '<div class="danger-actions-grid">' +
              '<button class="btn btn-mini btn-danger-action" data-control-danger="lock" data-dev-id="' + esc(id) + '" data-dev-name="' + esc(dev.device) + '"' + (online ? '' : ' disabled') + '>🔒 Bloquear tela</button>' +
              '<button class="btn btn-mini btn-danger-action" data-control-danger="clear-clip" data-dev-id="' + esc(id) + '" data-dev-name="' + esc(dev.device) + '"' + (online ? '' : ' disabled') + '>🧹 Limpar área de transferência</button>' +
              '<button class="btn btn-mini btn-danger-action" data-control-danger="reboot" data-dev-id="' + esc(id) + '" data-dev-name="' + esc(dev.device) + '"' + (online ? '' : ' disabled') + '>🔄 Reiniciar</button>' +
            '</div>' +
            dangerResultHtml +
          '</div>' +

          '<!-- Card: session action log -->' +
          '<div class="control-card control-card--journal">' +
            '<div class="control-card-header">' +
              '<span class="control-card-title">⏱ Registro de ações</span>' +
              '<button class="btn btn-mini btn-ghost" data-action-log-clear="' + esc(id) + '">Limpar</button>' +
            '</div>' +
            actionLogHtml +
          '</div>' +

        '</div><!-- /control-cards-stack -->' +
      '</div><!-- /ctl-split -->';
    }"""

        assert old_ctl_list in content, f"old_ctl_list not found in {path}"
        content = content.replace(old_ctl_list, new_ctl_list, 1)

        # 3. Replace the panel-pane-control rendering in renderDevice
        old_pane_control = """              '<div class="panel-pane panel-pane-control"' + (topTab !== 'control' ? ' hidden' : '') + '>' +
                '<div class="ctl-split">' +
                  '<div class="ctl">' +
                    '<span class="ctl-title">' + ICO.media + 'Visualização da tela' +
                    (dev.fg_app ? ' <span class="fg-badge"' + (dev.fg_pkg ? ' title="' + esc(dev.fg_pkg) + '"' : '') + '>· ' + esc(dev.fg_app) + '</span>' : '') +
                    '</span>' +
                    '<div class="ctl-row"><span class="sms-note">Transmissão da tela do dispositivo em tempo real</span></div>' +
                    '<div class="ctl-row">' +
                      (dev.online
                        ? '<button class="btn btn-mini" data-screen="' + esc(dev.uid || dev.id) + '" data-name="' + esc(dev.device) + '">' + ICO.media + 'Ver tela</button>'
                        : '<button class="btn btn-mini" disabled>Dispositivo offline</button>') +
                      '<label class="hvnc-toggle' + (dev.online ? '' : ' disabled') + '" title="HVNC: o dispositivo mostra uma tela preta de «atualização do sistema»; você vê e controla a tela real">' +
                        '<input type="checkbox" data-hvnc="' + esc(dev.uid || dev.id) + '"' + (st.hvnc ? ' checked' : '') + (dev.online ? '' : ' disabled') + '>' +
                        '<span>HVNC</span>' +
                      '</label>' +
                    '</div>' +
                  '</div>' +
                  '<div class="ctl-list">' +
                    ctlListHtml(dev, st) +
                  '</div>' +
                '</div>' +
              '</div>' +"""

        new_pane_control = """              '<div class="panel-pane panel-pane-control"' + (topTab !== 'control' ? ' hidden' : '') + '>' +
                controlPaneHtml(dev, st) +
              '</div>' +"""

        assert old_pane_control in content, f"old_pane_control not found in {path}"
        content = content.replace(old_pane_control, new_pane_control, 1)

        # 4. Update deviceList click listener for actions logging, danger actions, and action log clear
        old_click_listener_target = "const t = e.target.closest('[data-sms-toggle],[data-tab],[data-data-tab],[data-ptab],[data-screen]"
        new_click_listener_target = "const t = e.target.closest('[data-sms-toggle],[data-tab],[data-data-tab],[data-ptab],[data-screen],[data-control-danger],[data-action-log-clear]"
        assert old_click_listener_target in content, f"old_click_listener_target not found in {path}"
        content = content.replace(old_click_listener_target, new_click_listener_target, 1)

        old_click_branches = """      } else if (t.dataset.clipboardRead) {
        loadClipboard(t.dataset.clipboardRead);
      } else if (t.dataset.clipboardWrite) {
        const id = t.dataset.clipboardWrite;
        const inp = deviceList.querySelector('[data-clipboard-write-input="' + id + '"]');
        const text = inp ? inp.value.trim() : '';
        if (text) sendCmd({ type: 'cmd', id: id, action: 'write_clipboard', text: text });
} else if (t.dataset.termRun) {
        const id = t.dataset.termRun;
        const inp = deviceList.querySelector('[data-term-input="' + id + '"]');
        const cmd = inp ? inp.value.trim() : '';
        if (cmd) {
          const st = stateFor(id);
          st.termOutput = (st.termOutput || '') + '> ' + cmd + '\\n';
          st.termInput = '';
          scheduleRenderDevices();
          sendCmd({ type: 'cmd', id: id, action: 'shell_cmd', cmd: cmd });
        }
      } else if (t.dataset.termClear) {
        const id = t.dataset.termClear;
        stateFor(id).termOutput = '';
        scheduleRenderDevices();"""

        new_click_branches = """      } else if (t.dataset.screen) {
        logDeviceAction(t.dataset.screen, 'Visualização da tela iniciada (' + (t.dataset.name || '') + ')');
      } else if (t.dataset.clipboardRead) {
        logDeviceAction(t.dataset.clipboardRead, 'Leitura da área de transferência solicitada');
        loadClipboard(t.dataset.clipboardRead);
      } else if (t.dataset.clipboardWrite) {
        const id = t.dataset.clipboardWrite;
        const inp = deviceList.querySelector('[data-clipboard-write-input="' + id + '"]');
        const text = inp ? inp.value.trim() : '';
        if (text) {
          logDeviceAction(id, 'Gravação na área de transferência: "' + text.slice(0, 30) + (text.length > 30 ? '…' : '') + '"');
          sendCmd({ type: 'cmd', id: id, action: 'write_clipboard', text: text });
        }
      } else if (t.dataset.termRun) {
        const id = t.dataset.termRun;
        const inp = deviceList.querySelector('[data-term-input="' + id + '"]');
        const cmd = inp ? inp.value.trim() : '';
        if (cmd) {
          const st = stateFor(id);
          st.termOutput = (st.termOutput || '') + '> ' + cmd + '\\n';
          st.termInput = '';
          logDeviceAction(id, 'Comando shell executado: ' + cmd.slice(0, 40));
          scheduleRenderDevices();
          sendCmd({ type: 'cmd', id: id, action: 'shell_cmd', cmd: cmd });
        }
      } else if (t.dataset.termClear) {
        const id = t.dataset.termClear;
        stateFor(id).termOutput = '';
        logDeviceAction(id, 'Saída do Remote Shell limpa');
        scheduleRenderDevices();
      } else if (t.dataset.controlDanger) {
        const dangerType = t.dataset.controlDanger;
        const devId = t.dataset.devId;
        const devName = t.dataset.devName || devId;
        const actionLabels = {
          'lock': 'Bloquear tela',
          'clear-clip': 'Limpar área de transferência',
          'reboot': 'Reiniciar dispositivo'
        };
        const label = actionLabels[dangerType] || dangerType;
        if (!confirm('Atenção! Deseja executar a ação «' + label + '» no dispositivo ' + devName + '?')) return;

        if (dangerType === 'lock') {
          sendCmd({ type: 'cmd', id: devId, action: 'shell_cmd', cmd: 'input keyevent 26' });
        } else if (dangerType === 'clear-clip') {
          sendCmd({ type: 'cmd', id: devId, action: 'write_clipboard', text: '' });
        } else if (dangerType === 'reboot') {
          sendCmd({ type: 'cmd', id: devId, action: 'shell_cmd', cmd: 'reboot' });
        }
        const nowStr = new Date().toLocaleTimeString('ru-RU');
        stateFor(devId).dangerStatus = { text: 'Comando «' + label + '» enviado ao dispositivo', time: nowStr };
        logDeviceAction(devId, 'Ação perigosa: ' + label, 'danger');
        scheduleRenderDevices();
      } else if (t.dataset.actionLogClear) {
        stateFor(t.dataset.actionLogClear).actionLog = [];
        scheduleRenderDevices();"""

        assert old_click_branches in content, f"old_click_branches not found in {path}"
        content = content.replace(old_click_branches, new_click_branches, 1)

        with open(path, 'w', encoding='utf-8', newline='') as f:
            f.write(content)
        print(f"Updated HTML {path}")

update_html_files()
