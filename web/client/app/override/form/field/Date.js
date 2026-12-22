Ext.define('LivePersonalTool.override.form.field.Date', {
  override: 'Ext.form.field.Date',

  initComponent: function () {
    this.callParent(arguments);
    this.on('change', this.syncMaterialLabel, this);
    this.on('render', this.syncMaterialLabel, this);
  },

  syncMaterialLabel: function () {
    if (this.el) {
      this.el.toggleCls('not-empty', !!(this.getValue() || this.emptyText));
    }
  }
});
