Ext.define('LivePersonalTool.view.Vehicle', {
  extend: 'Ext.panel.Panel',
  alias: 'widget.lpt-vehicle',
  title: 'Vehicle Maintenance',
  border: false,
  scrollable: true,
  bodyStyle: 'background:transparent',

  initComponent: function () {
    var me = this;
    me.vehicleStore = me.createMasterStore('/vehicles', ['id', 'name', 'licensePlate', 'vehicleType', 'location'], 100);
    me.categoryStore = me.createMasterStore('/maintenance-categories', ['id', 'name', 'periodMonths', 'intervalKm'], 100);
    me.recordStore = Ext.create('Ext.data.Store', {
      fields: [
        'id', 'performedOn', 'vehicleId', 'vehicleName', 'licensePlate', 'categoryId',
        'categoryName', 'name', 'odometerKm', 'targetDate', 'targetOdometerKm', 'totalCostIDR', 'notes'
      ],
      pageSize: 10,
      autoLoad: true,
      proxy: {
        type: 'ajax',
        url: '/api/v1/maintenance?paginate=true',
        headers: { 'X-Client-ID': Api.getClientID() },
        reader: { type: 'json', rootProperty: 'data', totalProperty: 'total' },
        listeners: {
          exception: function (proxy, response) {
            var message = 'Could not load maintenance records.';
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
    me.items = [{
      xtype: 'container',
      width: '100%',
      layout: 'vbox',
      margin: '10 0 0 0',
      padding: '4 0 14 15',
      items: [
        { xtype: 'component', html: '<div class="lpt-subtitle">Track service schedules, documentation and costs.</div>' },
        {
          xtype: 'toolbar',
          width: '100%',
          margin: '10 0 0',
          items: [
            { text: 'Add maintenance', handler: function () { me.addMaintenance(); } },
            { text: 'Vehicle master', handler: function () { me.openVehicleMaster(); } },
            { text: 'Category master', handler: function () { me.openCategoryMaster(); } }
          ]
        }
      ]
    }, {
      xtype: 'container',
      layout: { type: 'column' },
      defaults: { xtype: 'panel', cls: 'lpt-card lpt-stat', columnWidth: 1 / 3, height: 118, margin: '0 10 12 0', bodyPadding: 10 },
      items: [
        { itemId: 'vehicleCount', html: me.statHTML('Total vehicles', '0', 'All vehicles') },
        { itemId: 'monthCost', html: me.statHTML('This month', Api.idr(0), 'All vehicles') },
        { itemId: 'yearCost', html: me.statHTML('This year', Api.idr(0), 'All vehicles') }
      ]
    }, {
      xtype: 'panel',
      cls: 'lpt-card',
      title: 'Maintenance records',
      margin: '0 10 12 0',
      items: [{
        xtype: 'toolbar',
        cls: 'lpt-toolbar',
        items: [
          { xtype: 'textfield', itemId: 'search', emptyText: 'Search maintenance', width: 135, enableKeyEvents: true, listeners: { keyup: { fn: me.reloadRecords, buffer: 350, scope: me } } },
          {
            xtype: 'tagfield', itemId: 'vehicleFilter', width: 220, emptyText: 'All vehicles',
            store: me.vehicleStore, displayField: 'name', valueField: 'id', queryMode: 'local',
            editable: false, filterPickList: true, listeners: { change: me.reloadRecords, scope: me }
          },
          {
            xtype: 'tagfield', itemId: 'categoryFilter', width: 220, emptyText: 'All categories',
            store: me.categoryStore, displayField: 'name', valueField: 'id', queryMode: 'local',
            editable: false, filterPickList: true, listeners: { change: me.reloadRecords, scope: me }
          },
          { xtype: 'datefield', itemId: 'fromDate', width: 115, emptyText: 'From', format: 'Y-m-d', submitFormat: 'Y-m-d', listeners: { change: me.reloadRecords, scope: me } },
          { xtype: 'datefield', itemId: 'toDate', width: 115, emptyText: 'To', format: 'Y-m-d', submitFormat: 'Y-m-d', listeners: { change: me.reloadRecords, scope: me } },
          { text: 'Clear filters', handler: function () { me.clearRecordFilters(); } }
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
          } },
          {
            xtype: 'actioncolumn', text: 'Actions', width: 104, tdCls: 'lpt-maintenance-actions',
            items: [
              {
                iconCls: 'x-fa fa-edit',
                tooltip: 'Edit maintenance',
                handler: function (grid, rowIndex) { me.editMaintenance(grid.getStore().getAt(rowIndex)); }
              },
              {
                iconCls: 'x-fa fa-trash',
                tooltip: 'Delete maintenance',
                handler: function (grid, rowIndex) { me.deleteMaintenance(grid.getStore().getAt(rowIndex)); }
              }
            ]
          }
        ],
        dockedItems: [{
          xtype: 'pagingtoolbar',
          store: me.recordStore,
          dock: 'bottom',
          displayInfo: true
        }]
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
    var params = new URLSearchParams({ paginate: 'true' });
    var search = me.down('#search').getValue();
    var vehicleIds = me.down('#vehicleFilter').getValue() || [];
    var categoryIds = me.down('#categoryFilter').getValue() || [];
    var from = me.down('#fromDate').getSubmitValue();
    var to = me.down('#toDate').getSubmitValue();
    if (!Ext.isArray(vehicleIds)) { vehicleIds = [vehicleIds]; }
    if (!Ext.isArray(categoryIds)) { categoryIds = [categoryIds]; }
    if (search) { params.set('search', search); }
    vehicleIds.forEach(function (id) { if (id) { params.append('vehicleId', id); } });
    categoryIds.forEach(function (id) { if (id) { params.append('categoryId', id); } });
    if (from) { params.set('from', from); }
    if (to) { params.set('to', to); }
    me.recordStore.getProxy().setUrl('/api/v1/maintenance?' + params.toString());
    me.recordStore.loadPage(1);
    var vehicleParams = new URLSearchParams({ period: 'month' });
    vehicleIds.forEach(function (id) { if (id) { vehicleParams.append('vehicleId', id); } });
    Api.request({
      url: '/maintenance/dashboard?' + vehicleParams.toString(),
      success: function (data) { me.down('#monthCost').update(me.statHTML('This month', Api.idr(data.expenditureIDR), vehicleIds.length ? 'Selected vehicles' : 'All vehicles')); }
    });
    vehicleParams.set('period', 'year');
    Api.request({
      url: '/maintenance/dashboard?' + vehicleParams.toString(),
      success: function (data) { me.down('#yearCost').update(me.statHTML('This year', Api.idr(data.expenditureIDR), vehicleIds.length ? 'Selected vehicles' : 'All vehicles')); }
    });
  },

  clearRecordFilters: function () {
    var me = this;
    var fields = ['#search', '#vehicleFilter', '#categoryFilter', '#fromDate', '#toDate'].map(function (selector) {
      return me.down(selector);
    });
    fields.forEach(function (field) { field.suspendEvents(); });
    me.down('#search').setValue('');
    me.down('#vehicleFilter').clearValue();
    me.down('#categoryFilter').clearValue();
    me.down('#fromDate').setValue(null);
    me.down('#toDate').setValue(null);
    fields.forEach(function (field) { field.resumeEvents(); });
    me.reloadRecords();
  },

  createMasterStore: function (url, fields, pageSize) {
    return Ext.create('Ext.data.Store', {
      fields: fields,
      pageSize: pageSize || 10,
      autoLoad: true,
      proxy: {
        type: 'ajax',
        url: '/api/v1' + url,
        headers: { 'X-Client-ID': Api.getClientID() },
        reader: { type: 'json', rootProperty: 'data', totalProperty: 'total' },
        listeners: {
          exception: function (proxy, response) {
            var message = 'Could not load master data.';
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
  },

  openVehicleMaster: function () {
    var me = this;
    var store = me.createMasterStore('/vehicles', ['id', 'name', 'licensePlate', 'vehicleType', 'location']);
    var grid = me.createMasterGrid({
      store: store,
      url: '/vehicles',
      fields: [
        { text: 'Vehicle name', dataIndex: 'name', flex: 1, editor: { xtype: 'textfield', allowBlank: false } },
        { text: 'License plate', dataIndex: 'licensePlate', width: 150, editor: { xtype: 'textfield', allowBlank: false } },
        {
          text: 'Type', dataIndex: 'vehicleType', width: 140,
          renderer: function (value) { return value === 'car' ? 'Car' : 'Motorcycle'; },
          editor: { xtype: 'combobox', editable: false, forceSelection: true, allowBlank: false, store: [['motorcycle', 'Motorcycle'], ['car', 'Car']] }
        },
        { text: 'Location', dataIndex: 'location', flex: 1, editor: { xtype: 'textfield' } }
      ],
      getData: function (record) {
        return {
          name: record.get('name'),
          licensePlate: record.get('licensePlate'),
          vehicleType: record.get('vehicleType'),
          location: record.get('location') || ''
        };
      },
      createRecord: function () {
        return { name: '', licensePlate: '', vehicleType: 'motorcycle', location: '' };
      },
      afterSave: function () {
        me.vehicleStore.load();
        me.refreshData();
      }
    });
    Ext.create('Ext.window.Window', { title: 'Vehicle master', modal: true, width: 900, height: 480, layout: 'fit', items: [grid] }).show();
  },

  openCategoryMaster: function () {
    var me = this;
    var store = me.createMasterStore('/maintenance-categories', ['id', 'name', 'periodMonths', 'intervalKm']);
    var grid = me.createMasterGrid({
      store: store,
      url: '/maintenance-categories',
      fields: [
        { text: 'Category name', dataIndex: 'name', flex: 1, editor: { xtype: 'textfield', allowBlank: false } },
        { text: 'Period (months)', dataIndex: 'periodMonths', width: 160, editor: { xtype: 'numberfield', minValue: 1, allowDecimals: false } },
        { text: 'Odometer interval (km)', dataIndex: 'intervalKm', width: 190, editor: { xtype: 'numberfield', minValue: 1, allowDecimals: false } }
      ],
      getData: function (record) {
        var data = { name: record.get('name') };
        ['periodMonths', 'intervalKm'].forEach(function (key) {
          var value = record.get(key);
          data[key] = value === '' || value === null ? null : Number(value);
        });
        return data;
      },
      createRecord: function () {
        return { name: '', periodMonths: null, intervalKm: null };
      },
      afterSave: function () {
        me.categoryStore.load();
      }
    });
    Ext.create('Ext.window.Window', { title: 'Category master', modal: true, width: 800, height: 420, layout: 'fit', items: [grid] }).show();
  },

  createMasterGrid: function (config) {
    var grid = Ext.create('Ext.grid.Panel', {
      store: config.store,
      border: false,
      tbar: [{
        text: 'Add',
        handler: function () {
          var record = Ext.create(config.store.getModel(), config.createRecord());
          config.store.insert(0, record);
          grid.findPlugin('rowediting').startEdit(record, 0);
        }
      }, {
        xtype: 'textfield',
        itemId: 'nameSearch',
        emptyText: 'Search by name',
        width: 220,
        listeners: {
          change: {
            buffer: 300,
            fn: function (field) {
              config.store.getProxy().setExtraParam('name', Ext.String.trim(field.getValue() || ''));
              config.store.loadPage(1);
            }
          }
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
            grid.setDisabled(true);
            Api.request({
              url: config.url + (isNew ? '' : '/' + encodeURIComponent(record.get('id'))),
              method: isNew ? 'POST' : 'PUT',
              data: config.getData(record),
              success: function (response) {
                if (isNew) { record.set('id', response.id); }
                record.commit();
                grid.setDisabled(false);
                config.store.load();
                config.afterSave();
              },
              failure: function (message) {
                if (isNew) {
                  config.store.remove(record);
                } else {
                  record.reject();
                }
                grid.setDisabled(false);
                Ext.Msg.alert('Save failed', Ext.String.htmlEncode(message));
              }
            });
          },
          canceledit: function (editor, context) {
            if (context.record.phantom) { config.store.remove(context.record); }
          }
        }
      }],
      columns: config.fields.concat([{
        xtype: 'actioncolumn',
        text: 'Action',
        width: 70,
        items: [{
          iconCls: 'x-fa fa-trash',
          tooltip: 'Delete',
          handler: function (actionGrid, rowIndex) {
            var record = actionGrid.getStore().getAt(rowIndex);
            Ext.Msg.confirm('Delete record?', 'Delete "' + Ext.String.htmlEncode(record.get('name')) + '"?', function (answer) {
              if (answer !== 'yes') { return; }
              Api.request({
                url: config.url + '/' + encodeURIComponent(record.get('id')),
                method: 'DELETE',
                success: function () {
                  config.store.load();
                  config.afterSave();
                },
                failure: function (message) {
                  Ext.Msg.alert('Delete failed', Ext.String.htmlEncode(message));
                }
              });
            });
          }
        }]
      }]),
      dockedItems: [{
        xtype: 'pagingtoolbar',
        store: config.store,
        dock: 'bottom',
        displayInfo: true
      }]
    });
    return grid;
  },

  editMaintenance: function (record) {
    var me = this;
    Api.request({
      url: '/maintenance/' + encodeURIComponent(record.get('id')),
      success: function (details) { me.addMaintenance(details); },
      failure: function (message) { Ext.Msg.alert('Load failed', Ext.String.htmlEncode(message)); }
    });
  },

  deleteMaintenance: function (record) {
    var me = this;
    Ext.Msg.confirm('Delete maintenance?', 'Delete "' + Ext.String.htmlEncode(record.get('name')) +
      '"? This will also remove its costs and documentation from the active record.', function (answer) {
      if (answer !== 'yes') { return; }
      Api.request({
        url: '/maintenance/' + encodeURIComponent(record.get('id')),
        method: 'DELETE',
        success: function () {
          me.refreshData();
          Api.toast('Maintenance record deleted.');
        },
        failure: function (message) { Ext.Msg.alert('Delete failed', Ext.String.htmlEncode(message)); }
      });
    });
  },

  addMaintenance: function (existingRecord) {
    var me = this;
    var isEditing = Boolean(existingRecord);
    var form;
    var window;
    var partsStore = Ext.create('Ext.data.Store', { fields: ['name', 'quantity', 'unitPriceIdr'], data: [] });
    var feesStore = Ext.create('Ext.data.Store', { fields: ['name', 'priceIdr'], data: [] });
    var documentsStore = Ext.create('Ext.data.Store', { fields: ['id', 'name', 'size', 'file', 'filePath'], data: [] });
    var formatAmount = function (amount) { return Api.idr(Math.round(amount || 0)); };
    var updateCostSummary = function () {
      if (!form || !form.rendered) { return; }
      var partsTotal = partsStore.getRange().reduce(function (total, record) {
        return total + Math.round((Number(record.get('quantity')) || 0) * (Number(record.get('unitPriceIdr')) || 0));
      }, 0);
      var feesTotal = feesStore.getRange().reduce(function (total, record) {
        return total + (Number(record.get('priceIdr')) || 0);
      }, 0);
      form.down('#partsTotal').setText('Sparepart total: ' + formatAmount(partsTotal));
      form.down('#feesTotal').setText('Service fees total: ' + formatAmount(feesTotal));
      form.down('#maintenanceTotal').setHtml('<div>Total: ' + formatAmount(partsTotal + feesTotal) + '</div>');
    };
    partsStore.on({ datachanged: updateCostSummary, update: updateCostSummary });
    feesStore.on({ datachanged: updateCostSummary, update: updateCostSummary });
    form = Ext.create('Ext.form.Panel', {
      bodyPadding: 14,
      layout: 'fit',
      items: [{
        xtype: 'container',
        itemId: 'wizardCards',
        layout: 'card',
        activeItem: 0,
        items: [{
          xtype: 'panel',
          title: 'Vehicle and maintenance details',
          border: false,
          bodyPadding: 10,
          scrollable: true,
          layout: 'anchor',
          defaults: { anchor: '100%' },
          items: [
            { xtype: 'combobox', name: 'vehicleId', fieldLabel: 'Vehicle', store: me.vehicleStore, displayField: 'name', valueField: 'id', queryMode: 'local', forceSelection: true, allowBlank: false },
            {
              xtype: 'combobox', name: 'categoryId', fieldLabel: 'Category', store: me.categoryStore,
              displayField: 'name', valueField: 'id', queryMode: 'local', forceSelection: true, allowBlank: false,
              listeners: {
                change: function () {
                  if (form.loadingMaintenanceRecord) { return; }
                  form.autoTargetDate = false;
                  form.autoTargetOdo = false;
                  me.updateTargets(form);
                }
              }
            },
            { xtype: 'textfield', name: 'name', fieldLabel: 'Maintenance name', allowBlank: false },
            { xtype: 'datefield', name: 'performedOn', fieldLabel: 'Maintenance date', format: 'Y-m-d', submitFormat: 'Y-m-d', value: new Date(), allowBlank: false, listeners: { change: function () { if (!form.loadingMaintenanceRecord) { me.updateTargets(form); } } } },
            { xtype: 'numberfield', name: 'odometerKm', fieldLabel: 'Odometer (km)', minValue: 0, allowDecimals: false, listeners: { change: function () { if (!form.loadingMaintenanceRecord) { me.updateTargets(form); } } } },
            { xtype: 'datefield', name: 'targetDate', fieldLabel: 'Target date', format: 'Y-m-d', submitFormat: 'Y-m-d', listeners: { change: function (field) { if (!form.loadingMaintenanceRecord && !field.autoChanging) { form.autoTargetDate = true; } } } },
            { xtype: 'numberfield', name: 'targetOdometerKm', fieldLabel: 'Target odometer (km)', minValue: 0, allowDecimals: false, listeners: { change: function (field) { if (!form.loadingMaintenanceRecord && !field.autoChanging) { form.autoTargetOdo = true; } } } }
          ]
        }, {
          xtype: 'panel',
          title: 'Spareparts and service fees',
          border: false,
          bodyPadding: 10,
          scrollable: true,
          layout: { type: 'vbox', align: 'stretch' },
          items: [{
            xtype: 'grid', title: 'Spareparts', store: partsStore, flex: 1, margin: '0 0 8',
            plugins: { ptype: 'rowediting', clicksToEdit: 1 },
            tbar: [{ text: 'Add sparepart', handler: function () { partsStore.add({ name: '', quantity: 1, unitPriceIdr: 0 }); } }],
            columns: [
              { text: 'Name', dataIndex: 'name', flex: 1, editor: { xtype: 'textfield', allowBlank: false } },
              { text: 'Quantity', dataIndex: 'quantity', width: 100, editor: { xtype: 'numberfield', minValue: 0.01 } },
              { text: 'Unit price (IDR)', dataIndex: 'unitPriceIdr', width: 150, editor: { xtype: 'numberfield', minValue: 0 }, renderer: Api.idr },
              { text: 'Subtotal', width: 145, renderer: function (value, meta, record) { return formatAmount(Number(record.get('quantity')) * Number(record.get('unitPriceIdr'))); } },
              { xtype: 'actioncolumn', width: 36, items: [{ iconCls: 'x-fa fa-times', handler: function (grid, row) { partsStore.removeAt(row); } }] }
            ],
            bbar: [{ xtype: 'tbfill' }, { xtype: 'tbtext', itemId: 'partsTotal', text: 'Sparepart total: Rp 0' }]
          }, {
            xtype: 'grid', title: 'Service fees', store: feesStore, flex: 1, margin: '0 0 8',
            plugins: { ptype: 'rowediting', clicksToEdit: 1 },
            tbar: [{ text: 'Add service fee', handler: function () { feesStore.add({ name: '', priceIdr: 0 }); } }],
            columns: [
              { text: 'Name', dataIndex: 'name', flex: 1, editor: { xtype: 'textfield', allowBlank: false } },
              { text: 'Price (IDR)', dataIndex: 'priceIdr', width: 150, editor: { xtype: 'numberfield', minValue: 0 }, renderer: Api.idr },
              { xtype: 'actioncolumn', width: 36, items: [{ iconCls: 'x-fa fa-times', handler: function (grid, row) { feesStore.removeAt(row); } }] }
            ],
            bbar: [{ xtype: 'tbfill' }, { xtype: 'tbtext', itemId: 'feesTotal', text: 'Service fees total: Rp 0' }]
          }, {
            xtype: 'component',
            itemId: 'maintenanceTotal',
            cls: 'lpt-maintenance-total',
            html: '<div class="lpt-maintenance-total">Total: Rp 0</div>',
            margin: '6 8'
          }]
        }, {
          xtype: 'panel',
          title: 'Notes and documentation',
          border: false,
          bodyPadding: 10,
          scrollable: true,
          layout: 'anchor',
          defaults: { anchor: '100%' },
          items: [
            { xtype: 'textareafield', name: 'notes', fieldLabel: 'Notes', height: 100 },
            {
              xtype: 'filefield',
              itemId: 'documentPicker',
              fieldLabel: 'Documentation images',
              buttonText: 'Choose files',
              accept: 'image/*',
              multiple: true,
              listeners: {
                change: function (field) {
                  var input = field.fileInputEl && field.fileInputEl.dom;
                  var files = input && input.files ? Array.prototype.slice.call(input.files) : [];
                  files.forEach(function (file) { documentsStore.add({ name: file.name, size: file.size, file: file }); });
                  field.reset();
                }
              }
            },
            {
              xtype: 'grid',
              title: 'Documentation files',
              store: documentsStore,
              height: 300,
              columns: [
                { text: 'File name', dataIndex: 'name', flex: 1 },
                { text: 'Size', dataIndex: 'size', width: 110, renderer: Ext.util.Format.fileSize },
                { xtype: 'actioncolumn', width: 45, items: [{ iconCls: 'x-fa fa-times', tooltip: 'Remove file', handler: function (grid, row) { documentsStore.removeAt(row); } }] }
              ]
            }
          ]
        }]
      }],
      dockedItems: [{
        xtype: 'toolbar',
        dock: 'bottom',
        items: [
          { xtype: 'tbtext', itemId: 'wizardStepLabel', text: 'Step 1 of 3: Vehicle details' },
          { xtype: 'tbfill' },
          {
            text: 'Back',
            itemId: 'wizardBack',
            disabled: true,
            handler: function () { me.setMaintenanceStep(form, form.maintenanceStep - 1); }
          },
          {
            text: 'Next',
            itemId: 'wizardNext',
            handler: function () {
              var current = form.down('#wizardCards').getLayout().getActiveItem();
              var valid = true;
              current.query('grid').forEach(function (grid) {
                var editor = grid.findPlugin('rowediting');
                if (editor && editor.editing) {
                  editor.completeEdit();
                  if (editor.editing) { valid = false; }
                }
                grid.getStore().each(function (record) {
                  var name = Ext.String.trim(record.get('name') || '');
                  var quantity = record.get('quantity');
                  var unitPrice = record.get('unitPriceIdr');
                  var feePrice = record.get('priceIdr');
                  if (!name || (quantity !== undefined && !(Number(quantity) > 0)) ||
                    (unitPrice !== undefined && !(Number(unitPrice) >= 0)) ||
                    (feePrice !== undefined && !(Number(feePrice) >= 0))) {
                    valid = false;
                  }
                });
              });
              current.query('field').forEach(function (field) { if (!field.isValid()) { valid = false; } });
              if (!valid) {
                if (current.query('grid').length) {
                  Ext.Msg.alert('Incomplete items', 'Enter a name and valid amounts for every sparepart and service fee.');
                }
                return;
              }
              me.setMaintenanceStep(form, form.maintenanceStep + 1);
            }
          },
          {
            text: 'Save maintenance',
            itemId: 'wizardSave',
            hidden: true,
            handler: function (button) {
              if (!form.getForm().isValid()) { return; }
              button.setDisabled(true);
              form.down('#wizardBack').setDisabled(true);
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
              data.existingImageIds = documentsStore.getRange().filter(function (record) {
                return Boolean(record.get('id'));
              }).map(function (record) { return record.get('id'); });
              Api.request({
                url: '/maintenance' + (isEditing ? '/' + encodeURIComponent(existingRecord.id) : ''),
                method: isEditing ? 'PUT' : 'POST',
                data: data,
                success: function (response) {
                  var maintenanceID = isEditing ? existingRecord.id : response.id;
                  var files = documentsStore.getRange().map(function (record) { return record.get('file'); }).filter(Boolean);
                  var uploads = files.reduce(function (promise, file) {
                    return promise.then(function () {
                      var body = new FormData();
                      body.append('image', file);
                      return fetch('/api/v1/maintenance/' + encodeURIComponent(maintenanceID) + '/images', {
                        method: 'POST', headers: { 'X-Client-ID': Api.getClientID() }, body: body
                      }).then(function (upload) {
                        if (!upload.ok) { throw new Error('An image upload failed.'); }
                      });
                    });
                  }, Promise.resolve());
                  uploads.then(function () {
                    window.close();
                    me.refreshData();
                    Api.toast(isEditing ? 'Maintenance record updated.' : 'Maintenance record saved.');
                  }).catch(function (error) {
                    window.close();
                    me.refreshData();
                    Ext.Msg.alert('Image upload failed', 'Maintenance record was saved, but a documentation image could not be uploaded: ' +
                      Ext.String.htmlEncode(error.message));
                  });
                },
                failure: function (message) {
                  button.setDisabled(false);
                  form.down('#wizardBack').setDisabled(form.maintenanceStep === 0);
                  Ext.Msg.alert('Save failed', Ext.String.htmlEncode(message));
                }
              });
            }
          },
          { text: 'Cancel', handler: function () { window.close(); } }
        ]
      }]
    });
    form.autoTargetDate = false;
    form.autoTargetOdo = false;
    form.loadingMaintenanceRecord = false;
    form.maintenanceStep = 0;
    window = Ext.create('Ext.window.Window', {
      title: isEditing ? 'Edit maintenance record' : 'Add maintenance record',
      modal: true,
      width: Math.min(800, Ext.Element.getViewportWidth() - 32),
      height: Math.min(760, Ext.Element.getViewportHeight() - 32),
      layout: 'fit',
      items: [form]
    });
    window.show();
    if (existingRecord) {
      form.loadingMaintenanceRecord = true;
      form.getForm().getFields().each(function (field) {
        var fieldName = field.getName();
        if (!fieldName || !Object.prototype.hasOwnProperty.call(existingRecord, fieldName)) { return; }
        field.setValue(existingRecord[fieldName]);
      });
      partsStore.loadData(existingRecord.spareParts || []);
      feesStore.loadData(existingRecord.serviceFees || []);
      documentsStore.loadData((existingRecord.images || []).map(function (image) {
        return { id: image.id, name: image.originalName, size: image.byteSize, filePath: image.filePath };
      }));
      form.loadingMaintenanceRecord = false;
    }
    updateCostSummary();
  },

  setMaintenanceStep: function (form, step) {
    var labels = ['Vehicle details', 'Spareparts and service fees', 'Notes and documentation'];
    if (step < 0 || step >= labels.length) { return; }
    form.maintenanceStep = step;
    form.down('#wizardCards').getLayout().setActiveItem(step);
    form.down('#wizardStepLabel').setText('Step ' + (step + 1) + ' of 3: ' + labels[step]);
    form.down('#wizardBack').setDisabled(step === 0);
    form.down('#wizardNext').setHidden(step === labels.length - 1);
    form.down('#wizardSave').setHidden(step !== labels.length - 1);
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
