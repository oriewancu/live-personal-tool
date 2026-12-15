Ext.define('LivePersonalTool.view.Backup', {
  extend: 'Ext.panel.Panel',
  alias: 'widget.lpt-backup',
  title: 'Local Backup & Restore',
  border: false,
  scrollable: true,
  bodyStyle: 'background:transparent',

  initComponent: function () {
    var me = this;
    me.items = [{
      xtype: 'container',
      margin: '10 0 0 0',
      padding: '4 0 14 15',
      items: [{ xtype: 'component', html: '<div class="lpt-page-title">Local Backup & Restore</div><div class="lpt-subtitle">Export or restore your SQLite data and uploaded images.</div>' }]
    }, {
      xtype: 'panel',
      cls: 'lpt-card',
      width: 720,
      bodyPadding: 20,
      items: [
        { xtype: 'component', html: '<h3>Download a local backup</h3><p class="lpt-muted">The archive contains your application database and uploaded images. Google Drive credentials are excluded.</p>' },
        { xtype: 'button', text: 'Download backup archive', cls: 'lpt-primary-button', margin: '0 0 24', handler: function () { window.location.assign('/api/v1/backup'); } },
        { xtype: 'component', html: '<h3>Restore from a backup</h3><p class="lpt-muted">Restoring replaces all current data and images. Download a backup first if you may need the current state.</p>' },
        {
          xtype: 'container',
          itemId: 'restoreForm',
          layout: { type: 'hbox', align: 'middle' },
          margin: '4 0 0',
          items: [
            {
              xtype: 'filefield',
              name: 'backup',
              fieldLabel: 'Backup ZIP',
              labelWidth: 90,
              buttonText: 'Choose file',
              accept: '.zip,application/zip',
              allowBlank: false,
              flex: 1
            },
            {
              xtype: 'button',
              text: 'Restore backup',
              cls: 'lpt-primary-button',
              margin: '0 0 0 10',
              handler: function () {
                var fileField = me.down('[name=backup]');
                var file = fileField.fileInputEl && fileField.fileInputEl.dom.files &&
                  fileField.fileInputEl.dom.files[0];
                if (!file) { Ext.Msg.alert('Select a file', 'Choose a backup ZIP file first.'); return; }
                Ext.Msg.confirm('Replace local data?', 'This replaces the current database and uploaded images. Continue?', function (answer) {
                  if (answer === 'yes') { me.restoreFile(file); }
                });
              }
            }
          ]
        }
      ]
    }];
    me.callParent();
  },

  restoreFile: function (file) {
    var body = new FormData();
    body.append('backup', file);
    Ext.getBody().mask('Validating and restoring backup…');
    fetch('/api/v1/restore', {
      method: 'POST',
      headers: { 'X-Client-ID': Api.getClientID() },
      body: body
    }).then(function (response) {
      return response.json().then(function (data) {
        if (!response.ok) { throw new Error(data.error || 'Restore failed.'); }
        return data;
      });
    }).then(function () {
      Ext.getBody().unmask();
      Api.toast('Backup restored. Reloading application data.');
      window.location.reload();
    }).catch(function (error) {
      Ext.getBody().unmask();
      Ext.Msg.alert('Restore failed', Ext.String.htmlEncode(error.message));
    });
  }
});
