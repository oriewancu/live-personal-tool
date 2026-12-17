Ext.define('LivePersonalTool.override.form.field.Text', {
  override: 'Ext.form.field.Text',

  setRawValue: function (value) {
    var rawValue = this.callParent(arguments);
    this.syncMaterialLabel();
    return rawValue;
  },

  syncMaterialLabel: function () {
    if (this.el) {
      this.el.toggleCls('not-empty', !!(this.getRawValue() || this.emptyText));
    }
  }
});
