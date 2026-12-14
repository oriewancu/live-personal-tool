Ext.define('LivePersonalTool.view.Vehicle', {
  extend: 'Ext.panel.Panel',
  alias: 'widget.lpt-vehicle',
  title: 'Vehicle Maintenance',
  border: false,
  scrollable: true,
  bodyStyle: 'background:transparent',

  initComponent: function () {
    var me = this;
    me.vehicleStore = Api.store('/vehicles', ['id', 'name', 'licensePlate', 'vehicleType', 'location']);
    me.categoryStore = Api.store('/maintenance-categories', ['id', 'name', 'periodMonths', 'intervalKm']);
    me.recordStore = Api.store('/maintenance?limit=10', [
      'id', 'performedOn', 'vehicleId', 'vehicleName', 'licensePlate', 'categoryId',
      'categoryName', 'name', 'odometerKm', 'targetDate', 'targetOdometerKm', 'totalCostIDR', 'notes'
    ]);
    me.items = [{
      xtype: 'container',
      width: '100%',
      layout: 'vbox',
      margin: '10 0 0 0',
      padding: '4 0 14 15',
      items: [
        { xtype: 'component', html: '<div class="lpt-page-title">Vehicle Maintenance</div><div class="lpt-subtitle">Track service schedules, documentation and costs.</div>' },
        {
          xtype: 'toolbar',
          width: '100%',
          margin: '10 0 0',
          items: [
            { text: 'Add maintenance', cls: 'lpt-primary-button', handler: function () { me.addMaintenance(); } },
            { text: 'Vehicle master', handler: function () { me.addVehicle(); } },
            { text: 'Category master', handler: function () { me.addCategory(); } }
          ]
        }
      ]
    }, {
      xtype: 'container',
      layout: { type: 'column' },
      defaults: { xtype: 'panel', cls: 'lpt-card lpt-stat', columnWidth: 0.5, height: 118, margin: '0 10 12 0', bodyPadding: 10 },
      items: [
        { itemId: 'vehicleCount', html: me.statHTML('Total vehicles', '0', 'All vehicles') },
        { itemId: 'monthCost', html: me.statHTML('This month', Api.idr(0), 'All vehicles') },
        { itemId: 'yearCost', html: me.statHTML('This year', Api.idr(0), 'All vehicles') }
      ]
    }, {
      xtype: 'panel',
      cls: 'lpt-card',
      title: 'Last 10 maintenance records',
      margin: '0 10 12 0',
      items: [{
        xtype: 'toolbar',
        cls: 'lpt-toolbar',
        items: [
          { xtype: 'textfield', itemId: 'search', emptyText: 'Search maintenance', width: 135, enableKeyEvents: true, listeners: { keyup: { fn: me.reloadRecords, buffer: 350, scope: me } } },
          {
            xtype: 'combobox', itemId: 'vehicleFilter', width: 130, emptyText: 'All vehicles',
            store: me.vehicleStore, displayField: 'name', valueField: 'id', queryMode: 'local', editable: false,
            listeners: { change: me.reloadRecords, scope: me }
          },
          {
            xtype: 'combobox', itemId: 'categoryFilter', width: 135, emptyText: 'All categories',
            store: me.categoryStore, displayField: 'name', valueField: 'id', queryMode: 'local', editable: false,
            listeners: { change: me.reloadRecords, scope: me }
          },
          { xtype: 'datefield', itemId: 'fromDate', width: 115, emptyText: 'From', format: 'Y-m-d', submitFormat: 'Y-m-d', listeners: { change: me.reloadRecords, scope: me } },
          { xtype: 'datefield', itemId: 'toDate', width: 115, emptyText: 'To', format: 'Y-m-d', submitFormat: 'Y-m-d', listeners: { change: me.reloadRecords, scope: me } },
          { xtype: 'tbfill' },
          { text: 'Refresh', handler: function () { me.refreshData(); } }
        ]
      }, {
        xtype: 'grid',
        itemId: 'recordsGrid',
        store: me.recordStore,
        minHeight: 420,
        columns: [
          { text: 'Date', dataIndex: 'performedOn', width: 110 },
          { text: 'Vehicle', dataIndex: 'vehicleName', flex: 1, renderer: function (value, meta, record) { return Ext.String.htmlEncode(value) + '<br><small>' + Ext.String.htmlEncode(record.get('licensePlate')) + '</small>'; } },
          { text: 'Category', dataIndex: 'categoryName', width: 130 },
          { text: 'Maintenance', dataIndex: 'name', flex: 1 },
          { text: 'Total cost', dataIndex: 'totalCostIDR', width: 140, renderer: Api.idr },
          { text: 'Next target', dataIndex: 'targetDate', width: 165, renderer: function (value, meta, record) {
            var date = value || '—';
            var odo = record.get('targetOdometerKm');
            return Ext.String.htmlEncode(date) + (odo ? ' / ' + Ext.util.Format.number(odo, '0,000') + ' km' : '');
          } }
        ]
      }]
    }];
    me.callParent();
  },

  statHTML: function (label, value, meta) {
    return '<div class="lpt-stat-label">' + Ext.String.htmlEncode(label) + '</div><div class="lpt-stat-value">' +
      Ext.String.htmlEncode(value) + '</div><div class="lpt-stat-meta">' + Ext.String.htmlEncode(meta) + '</div>';
  },

  refreshData: function () {
    var me = this;
    me.vehicleStore.load();
    me.categoryStore.load();
    me.reloadRecords();
    Api.request({
      url: '/maintenance/dashboard?period=month',
      success: function (month) {
        me.down('#vehicleCount').update(me.statHTML('Total vehicles', String(month.vehicleCount), 'All vehicles'));
        me.down('#monthCost').update(me.statHTML('This month', Api.idr(month.expenditureIDR), 'Selected vehicle filter'));
      }
    });
    Api.request({
      url: '/maintenance/dashboard?period=year',
      success: function (year) {
        me.down('#yearCost').update(me.statHTML('This year', Api.idr(year.expenditureIDR), 'Selected vehicle filter'));
      }
    });
  },

  reloadRecords: function () {
    var me = this;
    if (!me.rendered) { return; }
    var params = new URLSearchParams({ limit: '10' });
    var search = me.down('#search').getValue();
    var vehicleId = me.down('#vehicleFilter').getValue();
    var categoryId = me.down('#categoryFilter').getValue();
    var from = me.down('#fromDate').getSubmitValue();
    var to = me.down('#toDate').getSubmitValue();
    if (search) { params.set('search', search); }
    if (vehicleId) { params.set('vehicleId', vehicleId); }
    if (categoryId) { params.set('categoryId', categoryId); }
    if (from) { params.set('from', from); }
    if (to) { params.set('to', to); }
    me.recordStore.getProxy().setUrl('/api/v1/maintenance?' + params.toString());
    me.recordStore.load();
    var vehicleQuery = vehicleId ? '?vehicleId=' + encodeURIComponent(vehicleId) : '';
    Api.request({
      url: '/maintenance/dashboard?period=month' + (vehicleQuery ? '&' + vehicleQuery.slice(1) : ''),
      success: function (data) { me.down('#monthCost').update(me.statHTML('This month', Api.idr(data.expenditureIDR), vehicleId ? 'Selected vehicle' : 'All vehicles')); }
    });
    Api.request({
      url: '/maintenance/dashboard?period=year' + (vehicleQuery ? '&' + vehicleQuery.slice(1) : ''),
      success: function (data) { me.down('#yearCost').update(me.statHTML('This year', Api.idr(data.expenditureIDR), vehicleId ? 'Selected vehicle' : 'All vehicles')); }
    });
  },

  addVehicle: function () {
    var me = this;
    var form = Ext.create('Ext.form.Panel', {
      bodyPadding: 16,
      defaults: { anchor: '100%', labelWidth: 130 },
      items: [
        { xtype: 'textfield', name: 'name', fieldLabel: 'Vehicle name', allowBlank: false },
        { xtype: 'textfield', name: 'licensePlate', fieldLabel: 'License plate', allowBlank: false },
        { xtype: 'combobox', name: 'vehicleType', fieldLabel: 'Type', editable: false, value: 'motorcycle', store: [['motorcycle', 'Motorcycle'], ['car', 'Car']], allowBlank: false },
        { xtype: 'textfield', name: 'location', fieldLabel: 'Location' }
      ],
      buttons: [{
        text: 'Save vehicle', cls: 'lpt-primary-button',
        handler: function (button) {
          if (!form.getForm().isValid()) { return; }
          Api.saveJSON('/vehicles', form.getForm().getValues(), function () {
            button.up('window').close();
            me.vehicleStore.load();
            me.refreshData();
          });
        }
      }, { text: 'Cancel', handler: function (button) { button.up('window').close(); } }]
    });
    Ext.create('Ext.window.Window', { title: 'Add vehicle', modal: true, width: 480, layout: 'fit', items: [form] }).show();
  },

  addCategory: function () {
    var me = this;
    var form = Ext.create('Ext.form.Panel', {
      bodyPadding: 16,
      defaults: { anchor: '100%', labelWidth: 145 },
      items: [
        { xtype: 'textfield', name: 'name', fieldLabel: 'Category name', allowBlank: false },
        { xtype: 'numberfield', name: 'periodMonths', fieldLabel: 'Period (months)', minValue: 1, allowDecimals: false },
        { xtype: 'numberfield', name: 'intervalKm', fieldLabel: 'Odometer interval (km)', minValue: 1, allowDecimals: false }
      ],
      buttons: [{
        text: 'Save category', cls: 'lpt-primary-button',
        handler: function (button) {
          if (!form.getForm().isValid()) { return; }
          var data = form.getForm().getValues();
          ['periodMonths', 'intervalKm'].forEach(function (key) {
            if (data[key] === '') { delete data[key]; } else { data[key] = Number(data[key]); }
          });
          Api.saveJSON('/maintenance-categories', data, function () {
            button.up('window').close();
            me.categoryStore.load();
          });
        }
      }, { text: 'Cancel', handler: function (button) { button.up('window').close(); } }]
    });
    Ext.create('Ext.window.Window', { title: 'Add maintenance category', modal: true, width: 500, layout: 'fit', items: [form] }).show();
  },

  addMaintenance: function () {
    var me = this;
    var partsStore = Ext.create('Ext.data.Store', { fields: ['name', 'quantity', 'unitPriceIdr'], data: [] });
    var feesStore = Ext.create('Ext.data.Store', { fields: ['name', 'priceIdr'], data: [] });
    var form = Ext.create('Ext.form.Panel', {
      bodyPadding: 14,
      scrollable: true,
      defaults: { anchor: '100%', labelWidth: 145 },
      items: [
        { xtype: 'combobox', name: 'vehicleId', fieldLabel: 'Vehicle', store: me.vehicleStore, displayField: 'name', valueField: 'id', queryMode: 'local', forceSelection: true, allowBlank: false },
        {
          xtype: 'combobox', name: 'categoryId', fieldLabel: 'Category', store: me.categoryStore,
          displayField: 'name', valueField: 'id', queryMode: 'local', forceSelection: true, allowBlank: false,
          listeners: {
            change: function () { form.autoTargetDate = false; form.autoTargetOdo = false; me.updateTargets(form); }
          }
        },
        { xtype: 'textfield', name: 'name', fieldLabel: 'Maintenance name', allowBlank: false },
        { xtype: 'datefield', name: 'performedOn', fieldLabel: 'Maintenance date', format: 'Y-m-d', submitFormat: 'Y-m-d', value: new Date(), allowBlank: false, listeners: { change: function () { me.updateTargets(form); } } },
        { xtype: 'numberfield', name: 'odometerKm', fieldLabel: 'Odometer (km)', minValue: 0, allowDecimals: false, listeners: { change: function () { me.updateTargets(form); } } },
        { xtype: 'datefield', name: 'targetDate', fieldLabel: 'Target date', format: 'Y-m-d', submitFormat: 'Y-m-d', listeners: { change: function (field) { if (!field.autoChanging) { form.autoTargetDate = true; } } } },
        { xtype: 'numberfield', name: 'targetOdometerKm', fieldLabel: 'Target odometer (km)', minValue: 0, allowDecimals: false, listeners: { change: function (field) { if (!field.autoChanging) { form.autoTargetOdo = true; } } } },
        {
          xtype: 'grid', title: 'Spare parts', store: partsStore, height: 155, margin: '8 0',
          plugins: { ptype: 'rowediting', clicksToEdit: 1 },
          tbar: [{ text: 'Add part', handler: function () { partsStore.add({ name: '', quantity: 1, unitPriceIdr: 0 }); } }],
          columns: [
            { text: 'Name', dataIndex: 'name', flex: 1, editor: { xtype: 'textfield', allowBlank: false } },
            { text: 'Quantity', dataIndex: 'quantity', width: 100, editor: { xtype: 'numberfield', minValue: 0.01 } },
            { text: 'Unit price (IDR)', dataIndex: 'unitPriceIdr', width: 150, editor: { xtype: 'numberfield', minValue: 0 } },
            { xtype: 'actioncolumn', width: 36, items: [{ iconCls: 'x-fa fa-times', handler: function (grid, row) { partsStore.removeAt(row); } }] }
          ]
        },
        {
          xtype: 'grid', title: 'Service fees', store: feesStore, height: 145, margin: '8 0',
          plugins: { ptype: 'rowediting', clicksToEdit: 1 },
          tbar: [{ text: 'Add fee', handler: function () { feesStore.add({ name: '', priceIdr: 0 }); } }],
          columns: [
            { text: 'Name', dataIndex: 'name', flex: 1, editor: { xtype: 'textfield', allowBlank: false } },
            { text: 'Price (IDR)', dataIndex: 'priceIdr', width: 150, editor: { xtype: 'numberfield', minValue: 0 } },
            { xtype: 'actioncolumn', width: 36, items: [{ iconCls: 'x-fa fa-times', handler: function (grid, row) { feesStore.removeAt(row); } }] }
          ]
        },
        { xtype: 'textareafield', name: 'notes', fieldLabel: 'Notes' },
        { xtype: 'filefield', name: 'documents', fieldLabel: 'Documentation images', buttonText: 'Choose', multiple: true }
      ],
      buttons: [{
        text: 'Save maintenance', cls: 'lpt-primary-button',
        handler: function (button) {
          if (!form.getForm().isValid()) { return; }
          var data = form.getForm().getValues();
          ['odometerKm', 'targetOdometerKm'].forEach(function (key) {
            if (data[key] === '') { delete data[key]; } else { data[key] = Number(data[key]); }
          });
          data.spareParts = partsStore.getRange().map(function (record) {
            return { name: record.get('name'), quantity: Number(record.get('quantity')), unitPriceIdr: Number(record.get('unitPriceIdr')) };
          });
          data.serviceFees = feesStore.getRange().map(function (record) {
            return { name: record.get('name'), priceIdr: Number(record.get('priceIdr')) };
          });
          Api.request({
            url: '/maintenance', method: 'POST', data: data,
            success: function (response) {
              var input = form.down('filefield').fileInputEl.dom;
              var files = input.files ? Array.prototype.slice.call(input.files) : [];
              var uploads = files.reduce(function (promise, file) {
                return promise.then(function () {
                  var body = new FormData();
                  body.append('image', file);
                  return fetch('/api/v1/maintenance/' + encodeURIComponent(response.id) + '/images', {
                    method: 'POST', headers: { 'X-Client-ID': Api.getClientID() }, body: body
                  }).then(function (upload) {
                    if (!upload.ok) { throw new Error('An image upload failed.'); }
                  });
                });
              }, Promise.resolve());
              uploads.then(function () {
                button.up('window').close();
                me.refreshData();
                Api.toast('Maintenance record saved.');
              }).catch(function (error) {
                Ext.Msg.alert('Image upload failed', Ext.String.htmlEncode(error.message));
              });
            }
          });
        }
      }, { text: 'Cancel', handler: function (button) { button.up('window').close(); } }]
    });
    form.autoTargetDate = false;
    form.autoTargetOdo = false;
    Ext.create('Ext.window.Window', { title: 'Add maintenance record', modal: true, width: 800, height: 760, layout: 'fit', items: [form] }).show();
  },

  updateTargets: function (form) {
    var category = form.down('[name=categoryId]').getSelection();
    var dateField = form.down('[name=performedOn]');
    var odoField = form.down('[name=odometerKm]');
    if (!category) { return; }
    if (!form.autoTargetDate && category.get('periodMonths') && dateField.getValue()) {
      var source = dateField.getValue();
      var target = new Date(source.getTime());
      var originalDay = target.getDate();
      target.setDate(1);
      target.setMonth(target.getMonth() + Number(category.get('periodMonths')));
      var lastDay = new Date(target.getFullYear(), target.getMonth() + 1, 0).getDate();
      target.setDate(Math.min(originalDay, lastDay));
      var field = form.down('[name=targetDate]');
      field.autoChanging = true;
      field.setValue(target);
      field.autoChanging = false;
    }
    if (!form.autoTargetOdo && category.get('intervalKm') && odoField.getValue() !== null) {
      var odo = form.down('[name=targetOdometerKm]');
      odo.autoChanging = true;
      odo.setValue(Number(odoField.getValue()) + Number(category.get('intervalKm')));
      odo.autoChanging = false;
    }
  }
});
