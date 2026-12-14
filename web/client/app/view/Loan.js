Ext.define('LivePersonalTool.view.Loan', {
  extend: 'Ext.panel.Panel',
  alias: 'widget.lpt-loan',
  title: 'Credit Loan Monitor',
  border: false,
  scrollable: true,
  bodyStyle: 'background:transparent',

  initComponent: function () {
    var me = this;
    me.sourceStore = Api.store('/loan-sources', ['id', 'name', 'address']);
    me.loanStore = Api.store('/credit-loans', ['id', 'name', 'sourceName', 'principalIDR', 'installmentAmountIDR', 'installmentCount', 'done', 'shortfallIDR']);
    me.scheduleStore = Ext.create('Ext.data.Store', {
      fields: ['id', 'number', 'dueOn', 'installmentAmount', 'principalInstallment', 'interestAmount', 'remainingPrincipal', 'paidAmount', 'done'],
      proxy: { type: 'memory', data: [] }
    });
    me.items = [{
      xtype: 'container',
      width: '100%',
      layout: 'vbox',
      margin: '10 0 0 0',
      padding: '4 0 14 15',
      items: [
        { xtype: 'component', html: '<div class="lpt-page-title">Credit Loan Monitor</div><div class="lpt-subtitle">Simulate repayments and track installments.</div>' },
        {
          xtype: 'toolbar',
          width: '100%',
          margin: '10 0 0',
          items: [
            { text: 'New credit loan', cls: 'lpt-primary-button', handler: function () { me.openLoanForm(); } },
            { text: 'Source master', handler: function () { me.addSource(); } }
          ]
        }
      ]
    }, {
      xtype: 'panel',
      itemId: 'loanSummary',
      cls: 'lpt-card lpt-stat',
      margin: '0 10 12 0',
      height: 100,
      bodyPadding: 14,
      html: '<div class="lpt-stat-label">Total outstanding credit loan</div><div class="lpt-stat-value">Rp 0</div>'
    }, {
      xtype: 'panel',
      cls: 'lpt-card',
      title: 'Credit loans',
      margin: '0 10 12 0',
      items: [{
        xtype: 'grid',
        itemId: 'loanGrid',
        store: me.loanStore,
        minHeight: 230,
        selModel: { type: 'rowmodel', mode: 'SINGLE' },
        listeners: {
          select: function (selection, record) { me.loadSchedule(record); }
        },
        columns: [
          { text: 'Loan', dataIndex: 'name', flex: 1 },
          { text: 'Source', dataIndex: 'sourceName', flex: 1 },
          { text: 'Principal', dataIndex: 'principalIDR', width: 140, renderer: Api.idr },
          { text: 'Installment', dataIndex: 'installmentAmountIDR', width: 140, renderer: Api.idr },
          { text: 'Done', dataIndex: 'done', width: 95, renderer: function (value, meta, record) { return value + ' / ' + record.get('installmentCount'); } },
          { text: 'Shortfall', dataIndex: 'shortfallIDR', width: 135, renderer: Api.idr }
        ]
      }]
    }, {
      xtype: 'panel',
      cls: 'lpt-card',
      title: 'Installment schedule',
      margin: '0 10 12 0',
      items: [{
        xtype: 'grid',
        itemId: 'scheduleGrid',
        store: me.scheduleStore,
        minHeight: 300,
        columns: [
          { text: 'No.', dataIndex: 'number', width: 55 },
          { text: 'Due date', dataIndex: 'dueOn', width: 120 },
          { text: 'Installment', dataIndex: 'installmentAmount', width: 140, renderer: Api.idr },
          { text: 'Principal', dataIndex: 'principalInstallment', width: 130, renderer: Api.idr },
          { text: 'Interest', dataIndex: 'interestAmount', width: 130, renderer: Api.idr },
          { text: 'Remaining principal', dataIndex: 'remainingPrincipal', width: 160, renderer: Api.idr },
          { text: 'Paid', dataIndex: 'paidAmount', width: 130, renderer: Api.idr },
          {
            xtype: 'actioncolumn', width: 125,
            items: [{
              iconCls: 'x-fa fa-check',
              tooltip: 'Record payment',
              handler: function (grid, rowIndex) {
                var record = grid.getStore().getAt(rowIndex);
                var loan = me.down('#loanGrid').getSelectionModel().getSelection()[0];
                if (!loan) { return; }
                me.markPayment(loan, record);
              }
            }]
          }
        ]
      }]
    }, {
      xtype: 'panel',
      cls: 'lpt-card',
      title: 'Latest payments',
      margin: '0 10 12 0',
      items: [{
        xtype: 'grid',
        itemId: 'paymentGrid',
        height: 210,
        store: { fields: ['paidOn', 'loanName', 'amountIDR', 'installmentNumber'], proxy: { type: 'memory', data: [] } },
        columns: [
          { text: 'Date', dataIndex: 'paidOn', width: 120 },
          { text: 'Loan', dataIndex: 'loanName', flex: 1 },
          { text: 'Installment', dataIndex: 'installmentNumber', width: 110 },
          { text: 'Amount', dataIndex: 'amountIDR', width: 145, renderer: Api.idr }
        ]
      }]
    }];
    me.callParent();
  },

  refreshData: function () {
    var me = this;
    me.sourceStore.load();
    me.loanStore.load();
    Api.request({
      url: '/credit-loans/dashboard',
      success: function (data) {
        me.down('#loanSummary').update('<div class="lpt-stat-label">Total outstanding credit loan</div><div class="lpt-stat-value">' +
          Ext.String.htmlEncode(Api.idr(data.totalCreditLoanIDR)) + '</div>');
        me.down('#paymentGrid').getStore().loadData(data.latestPayments || []);
      }
    });
  },

  addSource: function () {
    var me = this;
    var form = Ext.create('Ext.form.Panel', {
      bodyPadding: 16,
      defaults: { anchor: '100%', labelWidth: 100 },
      items: [
        { xtype: 'textfield', name: 'name', fieldLabel: 'Name', allowBlank: false },
        { xtype: 'textareafield', name: 'address', fieldLabel: 'Address' }
      ],
      buttons: [{
        text: 'Save source', cls: 'lpt-primary-button',
        handler: function (button) {
          if (!form.getForm().isValid()) { return; }
          Api.saveJSON('/loan-sources', form.getForm().getValues(), function () {
            button.up('window').close();
            me.sourceStore.load();
          });
        }
      }, { text: 'Cancel', handler: function (button) { button.up('window').close(); } }]
    });
    Ext.create('Ext.window.Window', { title: 'Add loan source', modal: true, width: 450, layout: 'fit', items: [form] }).show();
  },

  openLoanForm: function () {
    var me = this;
    var scheduleStore = Ext.create('Ext.data.Store', {
      fields: ['number', 'dueOn', 'installmentAmount', 'principalInstallment', 'interestAmount', 'remainingPrincipal'],
      proxy: { type: 'memory', data: [] }
    });
    var form = Ext.create('Ext.form.Panel', {
      bodyPadding: 14,
      scrollable: true,
      defaults: { anchor: '100%', labelWidth: 145 },
      items: [
        { xtype: 'combobox', name: 'sourceId', fieldLabel: 'Source loan', store: me.sourceStore, displayField: 'name', valueField: 'id', queryMode: 'local', forceSelection: true, allowBlank: false },
        { xtype: 'textfield', name: 'programName', fieldLabel: 'Program name', allowBlank: false },
        { xtype: 'textfield', name: 'marketer', fieldLabel: 'Marketer' },
        { xtype: 'numberfield', name: 'principalIdr', fieldLabel: 'Loan amount (IDR)', minValue: 1, allowDecimals: false, allowBlank: false },
        { xtype: 'numberfield', name: 'termMonths', fieldLabel: 'Period (months)', minValue: 1, maxValue: 600, allowDecimals: false, allowBlank: false },
        { xtype: 'combobox', name: 'interestType', fieldLabel: 'Type', editable: false, value: 'flat', store: [['flat', 'Flat'], ['float', 'Float (reducing balance)']] },
        { xtype: 'numberfield', name: 'annualRatePercent', fieldLabel: 'Annual rate (%)', minValue: 0, decimalPrecision: 4, allowBlank: false },
        { xtype: 'datefield', name: 'startedOn', fieldLabel: 'Start date', format: 'Y-m-d', submitFormat: 'Y-m-d', value: new Date(), allowBlank: false },
        { xtype: 'button', text: 'Simulate schedule', handler: function () { me.simulate(form, scheduleStore); } },
        {
          xtype: 'grid', title: 'Simulation (annual rate)', store: scheduleStore, height: 220, margin: '8 0',
          columns: [
            { text: 'No.', dataIndex: 'number', width: 50 },
            { text: 'Due date', dataIndex: 'dueOn', width: 110 },
            { text: 'Installment', dataIndex: 'installmentAmount', flex: 1, renderer: Api.idr },
            { text: 'Principal', dataIndex: 'principalInstallment', flex: 1, renderer: Api.idr },
            { text: 'Remaining', dataIndex: 'remainingPrincipal', flex: 1, renderer: Api.idr }
          ]
        }
      ],
      buttons: [{
        text: 'Save credit loan', cls: 'lpt-primary-button',
        handler: function (button) {
          if (!form.getForm().isValid()) { return; }
          var data = form.getForm().getValues();
          ['principalIdr', 'termMonths', 'annualRatePercent'].forEach(function (key) { data[key] = Number(data[key]); });
          data.interestType = data.interestType.toLowerCase();
          Api.saveJSON('/credit-loans', data, function () {
            button.up('window').close();
            me.refreshData();
          });
        }
      }, { text: 'Cancel', handler: function (button) { button.up('window').close(); } }]
    });
    Ext.create('Ext.window.Window', { title: 'New credit loan', modal: true, width: 850, height: 760, layout: 'fit', items: [form] }).show();
  },

  simulate: function (form, store) {
    if (!form.getForm().isValid()) { return; }
    var data = form.getForm().getValues();
    ['principalIdr', 'termMonths', 'annualRatePercent'].forEach(function (key) { data[key] = Number(data[key]); });
    data.interestType = data.interestType.toLowerCase();
    Api.request({ url: '/credit-loans/simulate', method: 'POST', data: data, success: function (rows) { store.loadData(rows); } });
  },

  loadSchedule: function (loan) {
    var me = this;
    Api.request({
      url: '/credit-loans/' + encodeURIComponent(loan.get('id')) + '/installments',
      success: function (rows) { me.scheduleStore.loadData(rows); }
    });
  },

  markPayment: function (loan, installment) {
    var me = this;
    var form = Ext.create('Ext.form.Panel', {
      bodyPadding: 16,
      defaults: { anchor: '100%', labelWidth: 110 },
      items: [
        { xtype: 'datefield', name: 'paidOn', fieldLabel: 'Payment date', value: new Date(), format: 'Y-m-d', submitFormat: 'Y-m-d', allowBlank: false },
        { xtype: 'numberfield', name: 'amountIdr', fieldLabel: 'Amount (IDR)', value: installment.get('installmentAmount'), minValue: 1, allowDecimals: false, allowBlank: false }
      ],
      buttons: [{
        text: 'Record payment', cls: 'lpt-primary-button',
        handler: function (button) {
          if (!form.getForm().isValid()) { return; }
          var values = form.getForm().getValues();
          values.amountIdr = Number(values.amountIdr);
          values.installmentId = installment.get('id');
          Api.saveJSON('/credit-loans/' + encodeURIComponent(loan.get('id')) + '/payments', values, function () {
            button.up('window').close();
            me.loadSchedule(loan);
            me.loanStore.load();
            me.refreshData();
          });
        }
      }, { text: 'Cancel', handler: function (button) { button.up('window').close(); } }]
    });
    Ext.create('Ext.window.Window', { title: 'Mark installment payment', modal: true, width: 430, layout: 'fit', items: [form] }).show();
  }
});
