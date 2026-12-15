Ext.form.field.Number.prototype.submitLocaleSeparator = false;

Ext.application({
  name: 'LivePersonalTool',
  requires: [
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
    Ext.create('LivePersonalTool.view.Main');
  }
});
