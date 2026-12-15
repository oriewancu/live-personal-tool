Ext.define('LivePersonalTool.view.Dashboard', {
  extend: 'Ext.panel.Panel',
  alias: 'widget.lpt-dashboard',
  title: 'Overview',
  border: false,
  scrollable: true,
  bodyStyle: 'background:transparent',

  initComponent: function () {
    var narrow = Ext.Element.getViewportWidth() <= 720;
    this.items = [{
      xtype: 'container',
      margin: '10 0 0 0',
      padding: '4 0 14 15',
      items: [
        { xtype: 'component', html: '<div class="lpt-page-title">Your personal overview</div><div class="lpt-subtitle">A summary of health, vehicle costs and loan balances.</div>' }
      ]
    }, {
      xtype: 'container',
      itemId: 'statsRow',
      layout: 'column',
      defaults: {
        xtype: 'panel', cls: 'lpt-card lpt-stat', columnWidth: narrow ? 1 : 1 / 3,
        height: 125, margin: '0 10 12 0', bodyPadding: 14
      },
      items: [
        { itemId: 'weightCard', html: this.statHTML('Current weight', '—', 'Fit Track') },
        { itemId: 'vehicleCard', html: this.statHTML('Vehicle spending this month', 'Rp 0', 'Maintenance') },
        { itemId: 'loanCard', html: this.statHTML('Outstanding loan principal', 'Rp 0', 'Credit Loan') }
      ]
    }, {
      xtype: 'container',
      itemId: 'detailsRow',
      layout: 'column',
      defaults: {
        xtype: 'panel', cls: 'lpt-card', columnWidth: narrow ? 1 : 0.5,
        height: narrow ? 285 : undefined, minHeight: 285, margin: '0 10 12 0', bodyPadding: 14
      },
      items: [
        {
          title: 'Recent vehicle maintenance',
          itemId: 'recentMaintenance',
          items: [{
            xtype: 'grid',
            border: false,
            height: 230,
            store: Api.store('/maintenance?limit=5', ['performedOn', 'vehicleName', 'categoryName', 'name', 'totalCostIDR']),
            columns: [
              { text: 'Date', dataIndex: 'performedOn', width: 100 },
              { text: 'Vehicle', dataIndex: 'vehicleName', flex: 1 },
              { text: 'Work', dataIndex: 'name', flex: 1 },
              { text: 'Cost', dataIndex: 'totalCostIDR', width: 120, renderer: Api.idr }
            ]
          }]
        },
        {
          title: 'Latest loan payments',
          itemId: 'recentPayments',
          items: [{
            xtype: 'grid',
            border: false,
            height: 230,
            store: { fields: ['paidOn', 'loanName', 'amountIDR', 'installmentNumber'], proxy: { type: 'memory', data: [] } },
            columns: [
              { text: 'Date', dataIndex: 'paidOn', width: 100 },
              { text: 'Loan', dataIndex: 'loanName', flex: 1 },
              { text: 'Amount', dataIndex: 'amountIDR', width: 130, renderer: Api.idr }
            ]
          }]
        }
      ]
    }, {
      xtype: 'container',
      itemId: 'actionsRow',
      layout: 'column',
      defaults: { xtype: 'button', scale: 'large', columnWidth: narrow ? 1 : 1 / 3, margin: '0 10 10 0' },
      items: [
        { text: 'Log fit progress', handler: function () { Ext.ComponentQuery.query('lpt-main')[0].setPage('fit'); } },
        { text: 'Add maintenance', handler: function () { Ext.ComponentQuery.query('lpt-main')[0].setPage('vehicle'); } },
        { text: 'Record loan payment', handler: function () { Ext.ComponentQuery.query('lpt-main')[0].setPage('loan'); } }
      ]
    }];
    this.callParent();
  },

  syncResponsiveLayout: function (width) {
    var narrow = width <= 720;
    var rows = [
      { row: this.down('#statsRow'), columnWidth: narrow ? 1 : 1 / 3, height: 125 },
      { row: this.down('#detailsRow'), columnWidth: narrow ? 1 : 0.5, height: narrow ? 285 : 'auto' },
      { row: this.down('#actionsRow') }
    ];

    rows.forEach(function (item) {
      var columnWidth = item.columnWidth || (narrow ? 1 : 1 / 3);
      item.row.items.each(function (child) {
        child.columnWidth = columnWidth;
        if (item.height) {
          child.setHeight(item.height);
        }
      });
      item.row.updateLayout();
    });
  },

  statHTML: function (label, value, meta) {
    return '<div class="lpt-stat-label">' + Ext.String.htmlEncode(label) + '</div>' +
      '<div class="lpt-stat-value">' + Ext.String.htmlEncode(value) + '</div>' +
      '<div class="lpt-stat-meta">' + Ext.String.htmlEncode(meta) + '</div>';
  },

  refreshData: function () {
    var me = this;
    Api.request({
      url: '/fit/dashboard',
      success: function (fit) {
        var value = fit.current ? Ext.util.Format.number(fit.current.weightKg, '0.0') + ' kg' : 'Set up Fit Track';
        me.down('#weightCard').update(me.statHTML('Current weight', value, fit.weeklyActivityCount + ' activities this week'));
      }
    });
    Api.request({
      url: '/maintenance/dashboard?period=month',
      success: function (data) {
        me.down('#vehicleCard').update(me.statHTML('Vehicle spending this month', Api.idr(data.expenditureIDR), data.vehicleCount + ' vehicles'));
      }
    });
    Api.request({
      url: '/credit-loans/dashboard',
      success: function (data) {
        me.down('#loanCard').update(me.statHTML('Outstanding loan principal', Api.idr(data.totalCreditLoanIDR), 'All credit loans'));
        me.down('#recentPayments grid').getStore().loadData(data.latestPayments || []);
      }
    });
    me.down('#recentMaintenance grid').getStore().load();
  }
});
