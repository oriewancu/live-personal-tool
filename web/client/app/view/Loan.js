Ext.define('LivePersonalTool.view.Loan', {
  extend: 'Ext.panel.Panel',
  alias: 'widget.lpt-loan',
  title: 'Credit Loan Monitor',
  border: false,
  scrollable: true,
  bodyStyle: 'background:transparent',

  initComponent: function () {
    var me = this;
    me.sourceStore = Api.store('/loan-sources?active=true', ['id', 'name', 'address', 'active']);
    me.loanSourceFilterStore = Api.store('/loan-sources', ['id', 'name', 'active']);
    me.loanStore = Ext.create('Ext.data.Store', {
      fields: ['id', 'name', 'sourceName', 'marketer', 'interestType', 'monthlyRatePercent', 'principalIDR', 'installmentAmountIDR', 'installmentCount', 'done', 'remainingAmountIDR', 'shortfallIDR', 'availableBalanceIDR'],
      pageSize: 10,
      autoLoad: true,
      proxy: {
        type: 'ajax',
        url: '/api/v1/credit-loans',
        headers: { 'X-Client-ID': Api.getClientID() },
        reader: { type: 'json', rootProperty: 'data', totalProperty: 'total' },
        listeners: {
          exception: function (proxy, response) {
            var message = 'Could not load credit loans.';
            try {
              message = Ext.decode(response.responseText).error || message;
            } catch (error) {
              // Keep the generic message for non-JSON network failures.
            }
            Ext.Msg.alert('Load failed', Ext.String.htmlEncode(message));
          }
        }
      }
    });
    me.scheduleStore = Ext.create('Ext.data.Store', {
      fields: ['id', 'number', 'dueOn', 'installmentAmount', 'principalInstallment', 'interestAmount', 'remainingPrincipal', 'paidAmount', 'done'],
      proxy: { type: 'memory', data: [] }
    });
    me.loanPaymentsStore = Ext.create('Ext.data.Store', {
      fields: ['id', 'loanId', 'paidOn', 'installmentNumber', 'amountIDR', 'balanceUsedIDR'],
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
            { text: 'New credit loan', handler: function () { me.openLoanForm(); } },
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
        minHeight: 350,
        tbar: [
          {
            xtype: 'textfield',
            itemId: 'loanNameFilter',
            fieldLabel: 'Loan',
            labelWidth: 42,
            width: 270,
            emptyText: 'Search by name',
            listeners: {
              change: { fn: function () { me.applyLoanFilters(); }, buffer: 300 }
            }
          },
          {
            xtype: 'combobox',
            itemId: 'loanSourceFilter',
            fieldLabel: 'Source',
            labelWidth: 50,
            width: 300,
            store: me.loanSourceFilterStore,
            displayField: 'name',
            valueField: 'id',
            queryMode: 'local',
            editable: false,
            forceSelection: true,
            emptyText: 'All sources',
            listeners: {
              change: function () { me.applyLoanFilters(); }
            }
          },
          {
            text: 'Clear filters',
            handler: function () {
              var search = me.down('#loanNameFilter');
              var source = me.down('#loanSourceFilter');
              search.suspendEvents();
              source.suspendEvents();
              search.setValue('');
              source.clearValue();
              search.resumeEvents();
              source.resumeEvents();
              me.applyLoanFilters();
            }
          }
        ],
        dockedItems: [{
          xtype: 'pagingtoolbar',
          store: me.loanStore,
          dock: 'bottom',
          displayInfo: true
        }],
        selModel: { type: 'rowmodel', mode: 'SINGLE' },
        listeners: {
          select: function (selection, record) { me.loadSchedule(record); }
        },
        columns: [
          { text: 'Loan', dataIndex: 'name', flex: 2 },
          { text: 'Marketer', dataIndex: 'marketer', width: 140 },
          { text: 'Source', dataIndex: 'sourceName', flex: 1 },
          {
            text: 'Type',
            dataIndex: 'interestType',
            width: 90,
            renderer: function (value) { return value === 'float' ? 'Float' : 'Flat'; }
          },
          {
            text: 'Monthly rate',
            dataIndex: 'monthlyRatePercent',
            width: 115,
            renderer: function (value) { return Ext.util.Format.number(value, '0.####') + ' %'; }
          },
          { text: 'Principal', dataIndex: 'principalIDR', width: 140, renderer: Api.idr },
          { text: 'Installment', dataIndex: 'installmentAmountIDR', width: 140, renderer: Api.idr },
          { text: 'Done', dataIndex: 'done', width: 95, renderer: function (value, meta, record) { return value + ' / ' + record.get('installmentCount'); } },
          { text: 'Remaining installments', dataIndex: 'remainingAmountIDR', width: 170, renderer: Api.idr },
          { text: 'Overdue', dataIndex: 'shortfallIDR', width: 135, renderer: Api.idr },
          { text: 'Available balance', dataIndex: 'availableBalanceIDR', width: 150, renderer: Api.idr },
          {
            xtype: 'actioncolumn', width: 90,
            items: [{
              iconCls: 'x-fa fa-trash',
              tooltip: 'Delete loan',
              handler: function (grid, rowIndex) {
                me.deleteLoan(grid.getStore().getAt(rowIndex));
              }
            }]
          }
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
              isDisabled: function (view, rowIndex, colIndex, item, record) { return record.get('done'); },
              handler: function (grid, rowIndex) {
                var record = grid.getStore().getAt(rowIndex);
                var loan = me.down('#loanGrid').getSelectionModel().getSelection()[0];
                if (!loan || record.get('done')) { return; }
                me.markPayment(loan, record);
              }
            }]
          }
        ]
      }]
    }, {
      xtype: 'panel',
      cls: 'lpt-card',
      title: 'Payment history for selected loan',
      margin: '0 10 12 0',
      items: [{
        xtype: 'grid',
        itemId: 'loanPaymentsGrid',
        store: me.loanPaymentsStore,
        height: 230,
        plugins: [{
          ptype: 'rowediting',
          clicksToEdit: 2,
          autoCancel: false,
          listeners: {
            edit: function (editor, context) {
              var record = context.record;
              var paidOn = record.get('paidOn');
              if (Ext.isDate(paidOn)) { paidOn = Ext.Date.format(paidOn, 'Y-m-d'); }
              var grid = me.down('#loanPaymentsGrid');
              grid.setDisabled(true);
              Api.request({
                url: '/credit-loans/' + encodeURIComponent(record.get('loanId')) +
                  '/payments/' + encodeURIComponent(record.get('id')),
                method: 'PUT',
                data: { paidOn: paidOn },
                success: function () {
                  record.set('paidOn', paidOn);
                  record.commit();
                  grid.setDisabled(false);
                  me.refreshData();
                  var selected = me.down('#loanGrid').getSelectionModel().getSelection()[0];
                  if (selected && selected.get('id') === record.get('loanId')) {
                    me.loadPayments(selected);
                  }
                },
                failure: function (message) {
                  record.reject();
                  grid.setDisabled(false);
                  Ext.Msg.alert('Update failed', Ext.String.htmlEncode(message));
                }
              });
            }
          }
        }],
        columns: [
          {
            text: 'Date', dataIndex: 'paidOn', width: 140,
            editor: { xtype: 'datefield', format: 'Y-m-d', submitFormat: 'Y-m-d', allowBlank: false }
          },
          { text: 'Installment', dataIndex: 'installmentNumber', width: 110 },
          { text: 'Transfer', dataIndex: 'amountIDR', width: 145, renderer: Api.idr },
          { text: 'From balance', dataIndex: 'balanceUsedIDR', width: 145, renderer: Api.idr },
          {
            xtype: 'actioncolumn', width: 90,
            items: [{
              iconCls: 'x-fa fa-trash',
              tooltip: 'Delete payment',
              handler: function (grid, rowIndex) {
                me.deletePayment(grid.getStore().getAt(rowIndex));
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
        store: { fields: ['id', 'loanId', 'paidOn', 'loanName', 'amountIDR', 'balanceUsedIDR', 'installmentNumber'], proxy: { type: 'memory', data: [] } },
        columns: [
          { text: 'Date', dataIndex: 'paidOn', width: 120 },
          { text: 'Loan', dataIndex: 'loanName', flex: 1 },
          { text: 'Installment', dataIndex: 'installmentNumber', width: 110 },
          { text: 'Transfer', dataIndex: 'amountIDR', width: 145, renderer: Api.idr },
          { text: 'From balance', dataIndex: 'balanceUsedIDR', width: 145, renderer: Api.idr }
        ]
      }]
    }];
    me.callParent();
  },

  refreshData: function () {
    var me = this;
    me.sourceStore.load();
    me.loanSourceFilterStore.load();
    me.loanStore.loadPage(1);
    Api.request({
      url: '/credit-loans/dashboard',
      success: function (data) {
        me.down('#loanSummary').update('<div class="lpt-stat-label">Total outstanding credit loan</div><div class="lpt-stat-value">' +
          Ext.String.htmlEncode(Api.idr(data.totalCreditLoanIDR)) + '</div>');
        me.down('#paymentGrid').getStore().loadData(data.latestPayments || []);
      }
    });
  },

  applyLoanFilters: function () {
    var proxy = this.loanStore.getProxy();
    var search = this.down('#loanNameFilter').getValue() || '';
    var sourceId = this.down('#loanSourceFilter').getValue() || '';
    proxy.setExtraParam('search', Ext.String.trim(search));
    proxy.setExtraParam('sourceId', sourceId);
    this.loanStore.loadPage(1);
  },

  addSource: function () {
    var me = this;
    var sourceMasterStore = Api.store('/loan-sources', ['id', 'name', 'address', 'active', 'used']);
    var grid = Ext.create('Ext.grid.Panel', {
      store: sourceMasterStore,
      border: false,
      tbar: [{
        text: 'Add source',
        handler: function () {
          var record = Ext.create(sourceMasterStore.getModel(), {
            name: '',
            address: '',
            active: true,
            used: false
          });
          sourceMasterStore.insert(0, record);
          grid.findPlugin('rowediting').startEdit(record, 0);
        }
      }],
      plugins: [{
        ptype: 'rowediting',
        clicksToEdit: 2,
        autoCancel: false,
        saveBtnText: 'Save',
        cancelBtnText: 'Cancel',
        listeners: {
          edit: function (editor, context) {
            var record = context.record;
            var isNew = record.phantom;
            var data = {
              name: record.get('name'),
              address: record.get('address'),
              active: record.get('active')
            };
            grid.setDisabled(true);
            Api.request({
              url: '/loan-sources' + (isNew ? '' : '/' + encodeURIComponent(record.get('id'))),
              method: isNew ? 'POST' : 'PUT',
              data: data,
              success: function (response) {
                if (isNew) { record.set('id', response.id); }
                record.commit();
                grid.setDisabled(false);
                me.sourceStore.load();
                sourceMasterStore.load();
              },
              failure: function (message) {
                if (isNew) {
                  sourceMasterStore.remove(record);
                } else {
                  record.reject();
                }
                grid.setDisabled(false);
                Ext.Msg.alert('Save failed', Ext.String.htmlEncode(message));
              }
            });
          },
          canceledit: function (editor, context) {
            if (context.record.phantom) { sourceMasterStore.remove(context.record); }
          }
        }
      }],
      columns: [
        { text: 'Name', dataIndex: 'name', flex: 1, editor: { xtype: 'textfield', allowBlank: false } },
        { text: 'Address', dataIndex: 'address', flex: 2, editor: { xtype: 'textfield' } },
        {
          text: 'Active',
          dataIndex: 'active',
          width: 100,
          renderer: function (value) { return value ? 'Active' : 'Inactive'; },
          editor: { xtype: 'checkbox', inputValue: true, uncheckedValue: false }
        },
        {
          xtype: 'actioncolumn',
          text: 'Action',
          width: 90,
          items: [{
            getClass: function (value, metadata, record) {
              if (!record.get('used')) { return 'x-fa fa-trash'; }
              return record.get('active') ? 'x-fa fa-ban' : 'x-fa fa-check';
            },
            getTip: function (value, metadata, record) {
              if (!record.get('used')) { return 'Delete source'; }
              return record.get('active') ? 'Deactivate source' : 'Activate source';
            },
            handler: function (actionGrid, rowIndex) {
              var source = actionGrid.getStore().getAt(rowIndex);
              if (source.get('used')) {
                me.setSourceActive(source, !source.get('active'), sourceMasterStore);
              } else {
                me.deleteSource(source, sourceMasterStore);
              }
            }
          }]
        }
      ]
    });
    Ext.create('Ext.window.Window', {
      title: 'Source master',
      modal: true,
      width: 780,
      height: 440,
      layout: 'fit',
      items: [grid]
    }).show();
  },

  setSourceActive: function (source, active, sourceMasterStore) {
    var me = this;
    var action = active ? 'Activate' : 'Deactivate';
    Ext.Msg.confirm(action + ' source?', action + ' "' + Ext.String.htmlEncode(source.get('name')) + '"?', function (answer) {
      if (answer !== 'yes') { return; }
      Api.request({
        url: '/loan-sources/' + encodeURIComponent(source.get('id')),
        method: 'PUT',
        data: {
          name: source.get('name'),
          address: source.get('address'),
          active: active
        },
        success: function () {
          source.set('active', active);
          source.commit();
          sourceMasterStore.load();
          me.sourceStore.load();
        }
      });
    });
  },

  deleteSource: function (source, sourceMasterStore) {
    var me = this;
    Ext.Msg.confirm('Delete source?', 'Delete "' + Ext.String.htmlEncode(source.get('name')) + '"? This source will be removed from the active list and kept as a sync tombstone.', function (answer) {
      if (answer !== 'yes') { return; }
      Api.request({
        url: '/loan-sources/' + encodeURIComponent(source.get('id')),
        method: 'DELETE',
        success: function () {
          sourceMasterStore.remove(source);
          me.sourceStore.load();
        },
        failure: function (message) {
          Ext.Msg.alert('Delete failed', Ext.String.htmlEncode(message));
        }
      });
    });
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
      defaults: { anchor: '100%' },
      items: [
        { xtype: 'combobox', name: 'sourceId', fieldLabel: 'Source loan', store: me.sourceStore, displayField: 'name', valueField: 'id', queryMode: 'local', forceSelection: true, allowBlank: false },
        { xtype: 'textfield', name: 'programName', fieldLabel: 'Program name', allowBlank: false },
        { xtype: 'textfield', name: 'marketer', fieldLabel: 'Marketer' },
        { xtype: 'numberfield', name: 'principalIdr', fieldLabel: 'Loan amount (IDR)', minValue: 1, allowDecimals: false, allowBlank: false },
        { xtype: 'numberfield', name: 'termMonths', fieldLabel: 'Period (months)', minValue: 1, maxValue: 600, allowDecimals: false, allowBlank: false },
        { xtype: 'combobox', name: 'interestType', fieldLabel: 'Type', editable: false, value: 'flat', store: [['flat', 'Flat'], ['float', 'Float (reducing balance)']] },
        { xtype: 'numberfield', name: 'monthlyRatePercent', fieldLabel: 'Monthly rate (%)', minValue: 0, decimalPrecision: 4, allowBlank: false },
        { xtype: 'datefield', name: 'startedOn', fieldLabel: 'Start date', format: 'Y-m-d', submitFormat: 'Y-m-d', value: new Date(), allowBlank: false },
        { xtype: 'button', text: 'Simulate schedule', handler: function () { me.simulate(form, scheduleStore); } },
        {
          xtype: 'grid', title: 'Simulation (monthly rate)', store: scheduleStore, height: 220, margin: '8 0',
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
        text: 'Save credit loan',
        handler: function (button) {
          if (!form.getForm().isValid()) { return; }
          var data = form.getForm().getValues();
          ['principalIdr', 'termMonths', 'monthlyRatePercent'].forEach(function (key) { data[key] = Number(data[key]); });
          data.interestType = data.interestType.toLowerCase();
          Api.saveJSON('/credit-loans', data, function () {
            button.up('window').close();
            me.refreshData();
          });
        }
      }, { text: 'Cancel', handler: function (button) { button.up('window').close(); } }]
    });
    Ext.create('Ext.window.Window', {
      title: 'New credit loan',
      modal: true,
      width: Math.min(850, Ext.Element.getViewportWidth() - 32),
      height: Math.min(760, Ext.Element.getViewportHeight() - 32),
      layout: 'fit',
      items: [form]
    }).show();
  },

  simulate: function (form, store) {
    if (!form.getForm().isValid()) { return; }
    var data = form.getForm().getValues();
    ['principalIdr', 'termMonths', 'monthlyRatePercent'].forEach(function (key) { data[key] = Number(data[key]); });
    data.interestType = data.interestType.toLowerCase();
    Api.request({ url: '/credit-loans/simulate', method: 'POST', data: data, success: function (rows) { store.loadData(rows); } });
  },

  loadSchedule: function (loan) {
    var me = this;
    Api.request({
      url: '/credit-loans/' + encodeURIComponent(loan.get('id')) + '/installments',
      success: function (rows) { me.scheduleStore.loadData(rows); }
    });
    me.loadPayments(loan);
  },

  loadPayments: function (loan) {
    var me = this;
    Api.request({
      url: '/credit-loans/' + encodeURIComponent(loan.get('id')) + '/payments',
      success: function (rows) { me.loanPaymentsStore.loadData(rows); }
    });
  },

  deleteLoan: function (loan) {
    var me = this;
    Ext.Msg.confirm('Delete credit loan?', 'This will remove the loan, its installments, and payment history from the monitor. Continue?', function (answer) {
      if (answer !== 'yes') { return; }
      Api.request({
        url: '/credit-loans/' + encodeURIComponent(loan.get('id')),
        method: 'DELETE',
        success: function () {
          var selectionModel = me.down('#loanGrid').getSelectionModel();
          var selected = selectionModel.getSelection()[0];
          if (selected && selected.get('id') === loan.get('id')) {
            selectionModel.deselectAll();
            me.scheduleStore.removeAll();
            me.loanPaymentsStore.removeAll();
          }
          me.refreshData();
        }
      });
    });
  },

  deletePayment: function (payment) {
    var me = this;
    Ext.Msg.confirm('Delete payment?', 'This will remove the payment and update the available balance. Continue?', function (answer) {
      if (answer !== 'yes') { return; }
      Api.request({
        url: '/credit-loans/' + encodeURIComponent(payment.get('loanId')) +
          '/payments/' + encodeURIComponent(payment.get('id')),
        method: 'DELETE',
        success: function () {
          var selected = me.down('#loanGrid').getSelectionModel().getSelection()[0];
          if (selected && selected.get('id') === payment.get('loanId')) {
            me.loadSchedule(selected);
          }
          me.refreshData();
        }
      });
    });
  },

  markPayment: function (loan, installment) {
    var me = this;
    var availableBalance = Number(loan.get('availableBalanceIDR') || 0);
    var installmentRemainder = Math.max(0,
      Number(installment.get('installmentAmount')) - Number(installment.get('paidAmount')));
    var form = Ext.create('Ext.form.Panel', {
      bodyPadding: 16,
      defaults: { anchor: '100%' },
      scrollable: true,
      items: [
        { xtype: 'datefield', name: 'paidOn', fieldLabel: 'Payment date', value: new Date(), format: 'Y-m-d', submitFormat: 'Y-m-d', allowBlank: false },
        { xtype: 'displayfield', fieldLabel: 'Installment remaining', value: Api.idr(installmentRemainder) },
        { xtype: 'displayfield', fieldLabel: 'Available balance', value: Api.idr(availableBalance) },
        {
          xtype: 'checkboxfield',
          name: 'useAvailableBalance',
          inputValue: true,
          uncheckedValue: false,
          disabled: availableBalance <= 0,
          boxLabel: 'Apply available balance to this installment',
          listeners: {
            change: function (field, checked) {
              var transferField = field.up('form').down('[name=amountIdr]');
              var balanceUsed = checked ? Math.min(availableBalance, installmentRemainder) : 0;
              transferField.setValue(installmentRemainder - balanceUsed);
            }
          }
        },
        { xtype: 'numberfield', name: 'amountIdr', fieldLabel: 'Transfer (IDR)', value: installmentRemainder, minValue: 0, allowDecimals: false, allowBlank: false }
      ],
      buttons: [{
        text: 'Record payment',
        handler: function (button) {
          if (!form.getForm().isValid()) { return; }
          var values = form.getForm().getValues();
          values.amountIdr = Number(values.amountIdr);
          values.useAvailableBalance = form.down('[name=useAvailableBalance]').getValue() === true;
          if (values.amountIdr === 0 && (!values.useAvailableBalance || availableBalance === 0)) {
            form.down('[name=amountIdr]').markInvalid('Enter a transfer amount or use available balance.');
            return;
          }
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
    Ext.create('Ext.window.Window', {
      title: 'Mark installment payment',
      modal: true,
      width: Math.min(430, Ext.Element.getViewportWidth() - 32),
      maxHeight: Ext.Element.getViewportHeight() - 32,
      layout: 'fit',
      items: [form]
    }).show();
  }
});
