Ext.form.field.Number.prototype.submitLocaleSeparator = false;

Ext.application({
  name: 'LivePersonalTool',
  requires: [
    'LivePersonalTool.override.form.field.Date',
    'LivePersonalTool.override.form.field.Text',
    'LivePersonalTool.service.Api',
    'LivePersonalTool.view.Main',
    'LivePersonalTool.view.Dashboard',
    'LivePersonalTool.view.Fit',
    'LivePersonalTool.view.Vehicle',
    'LivePersonalTool.view.Loan',
    'LivePersonalTool.view.Profile',
    'LivePersonalTool.view.Backup',
    'LivePersonalTool.view.Sync'
  ],
  launch: function () {
    window.Api = LivePersonalTool.service.Api;
    Ext.manifest = Ext.manifest || {};
    Ext.manifest.material = Ext.manifest.material || {};
    Ext.manifest.material.toolbar = Ext.manifest.material.toolbar || {
      color: '#009688',
      dynamic: true
    };
    Ext.theme.Material.setColors({ base: 'teal', accent: 'teal' });
    Ext.create('LivePersonalTool.view.Main');
  }
});
