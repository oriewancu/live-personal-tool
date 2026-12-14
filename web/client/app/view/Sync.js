Ext.define('LivePersonalTool.view.Sync', {
  extend: 'Ext.panel.Panel',
  alias: 'widget.lpt-sync',
  title: 'Google Drive Sync',
  border: false,
  scrollable: true,
  bodyStyle: 'background:transparent',

  initComponent: function () {
    var me = this;
    me.authPopup = null;
    me.onGoogleDriveMessage = function (event) {
      if (event.source !== me.authPopup || !event.data || event.data.type !== 'lpt-google-drive-connected') {
        return;
      }
      me.authPopup = null;
      me.refreshData();
      Api.toast('Google Drive connected.');
    };
    window.addEventListener('message', me.onGoogleDriveMessage);
    me.on('destroy', function () {
      window.removeEventListener('message', me.onGoogleDriveMessage);
    });
    me.conflictStore = Ext.create('Ext.data.Store', {
      fields: ['id', 'entityType', 'recordId', 'local', 'remote', 'remoteUpdatedAt', 'detectedAt'],
      proxy: { type: 'memory', data: [] }
    });
    me.items = [{
      xtype: 'container',
      layout: { type: 'hbox', align: 'middle' },
      margin: '10 0 0 0',
      padding: '4 0 14 15',
      items: [
        { xtype: 'component', flex: 1, html: '<div class="lpt-page-title">Google Drive Sync</div><div class="lpt-subtitle">Sync local changes, review conflicts, and preserve offline data.</div>' },
        { xtype: 'button', text: 'Connect Google Drive', itemId: 'connectButton', handler: function () { me.connect(); } },
        { xtype: 'button', text: 'Sync now', cls: 'lpt-primary-button', margin: '0 0 0 8', handler: function () { me.runSync(); } }
      ]
    }, {
      xtype: 'panel',
      cls: 'lpt-card lpt-stat',
      itemId: 'syncStatus',
      margin: '0 10 12 0',
      bodyPadding: 16,
      html: '<div class="lpt-stat-value">Checking sync status…</div>'
    }, {
      xtype: 'panel',
      cls: 'lpt-card',
      title: 'Sync conflicts',
      margin: '0 10 12 0',
      items: [{
        xtype: 'grid',
        itemId: 'conflictGrid',
        store: me.conflictStore,
        height: 250,
        columns: [
          { text: 'Entity', dataIndex: 'entityType', width: 180 },
          { text: 'Record ID', dataIndex: 'recordId', flex: 1 },
          { text: 'Detected', dataIndex: 'detectedAt', width: 190 },
          {
            xtype: 'actioncolumn', width: 140,
            items: [{
              text: 'Review',
              handler: function (grid, rowIndex) { me.reviewConflict(grid.getStore().getAt(rowIndex)); }
            }]
          }
        ]
      }]
    }];
    me.callParent();
  },

  refreshData: function () {
    var me = this;
    Api.request({
      url: '/sync/status',
      success: function (status) {
        me.down('#syncStatus').update(
          '<div class="lpt-stat-value">' + (status.connected ? 'Connected to Google Drive' : 'Google Drive is not connected') + '</div>' +
          '<div class="lpt-stat-meta">' + Ext.String.htmlEncode(status.pendingCount + ' pending • ' + status.conflictCount + ' conflicts • Last sync: ' + (status.lastSyncedAt || 'Never')) + '</div>'
        );
        me.down('#connectButton').setVisible(!status.connected);
      }
    });
    Api.request({
      url: '/sync/conflicts',
      success: function (rows) { me.conflictStore.loadData(rows); }
    });
  },

  connect: function () {
    var me = this;
    var popup = window.open('about:blank', 'lptGoogleDriveAuth');
    me.authPopup = popup;
    Api.request({
      url: '/sync/connect',
      method: 'POST',
      data: {},
      success: function (response) {
        if (popup) {
          popup.location = response.authUrl;
        } else {
          window.location.assign(response.authUrl);
        }
      },
      failure: function (message) {
        if (popup) { popup.close(); }
        me.authPopup = null;
        Ext.Msg.alert('Google Drive setup', Ext.String.htmlEncode(message));
      }
    });
  },

  runSync: function () {
    var me = this;
    Api.request({
      url: '/sync/execute',
      method: 'POST',
      data: {},
      success: function (response) {
        Api.toast('Synced ' + response.recordCount + ' records.');
        me.refreshData();
      }
    });
  },

  reviewConflict: function (record) {
    var me = this;
    var data = record.getData();
    var local = data.local.payload || {};
    var remote = data.remote.payload || {};
    var fields = Object.keys(local).filter(function (key) {
      return ['id', 'updated_at', 'base_updated_at', 'last_modified_by', 'is_deleted', 'sync_status'].indexOf(key) === -1;
    });
    var html = '<div class="lpt-conflict-local"><h3>Local version</h3><pre>' +
      Ext.String.htmlEncode(JSON.stringify(local, null, 2)) + '</pre></div><div class="lpt-conflict-remote"><h3>Google Drive version</h3><pre>' +
      Ext.String.htmlEncode(JSON.stringify(remote, null, 2)) + '</pre></div>';
    Ext.create('Ext.window.Window', {
      title: 'Resolve sync conflict',
      modal: true,
      width: 780,
      height: 600,
      layout: 'fit',
      items: [{ xtype: 'panel', scrollable: true, bodyPadding: 16, html: html }],
      buttons: [
        { text: 'Accept Google Drive', handler: function (button) { me.resolveConflict(data.id, 'accept_remote', null, button); } },
        { text: 'Keep local', handler: function (button) { me.resolveConflict(data.id, 'keep_local', null, button); } },
        { text: 'Manual merge', handler: function (button) {
          button.up('window').close();
          me.manualMerge(data.id, local, fields);
        } },
        { text: 'Close', handler: function (button) { button.up('window').close(); } }
      ]
    }).show();
  },

  manualMerge: function (conflictID, local, fields) {
    var payload = {};
    fields.forEach(function (key) { payload[key] = local[key]; });
    Ext.create('Ext.window.Window', {
      title: 'Manual merge (edit JSON fields)',
      modal: true,
      width: 640,
      height: 500,
      layout: 'fit',
      items: [{ xtype: 'textareafield', itemId: 'mergePayload', value: JSON.stringify(payload, null, 2) }],
      buttons: [{
        text: 'Save merge',
        cls: 'lpt-primary-button',
        handler: function (button) {
          var value;
          try {
            value = Ext.decode(button.up('window').down('#mergePayload').getValue());
          } catch (error) {
            Ext.Msg.alert('Invalid JSON', 'Enter a JSON object with the fields to keep.');
            return;
          }
          if (!value || Array.isArray(value) || typeof value !== 'object') {
            Ext.Msg.alert('Invalid JSON', 'The merge payload must be a JSON object.');
            return;
          }
          button.up('window').close();
          Ext.ComponentQuery.query('lpt-sync')[0].resolveConflict(conflictID, 'manual', value);
        }
      }]
    }).show();
  },

  resolveConflict: function (id, action, payload, button) {
    var me = this;
    Api.request({
      url: '/sync/conflicts/' + encodeURIComponent(id) + '/resolve',
      method: 'POST',
      data: { action: action, payload: payload },
      success: function () {
        if (button) { button.up('window').close(); }
        Api.toast('Conflict resolved.');
        me.refreshData();
      }
    });
  }
});
