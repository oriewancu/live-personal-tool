Ext.define('LivePersonalTool.view.Fit', {
  extend: 'Ext.panel.Panel',
  alias: 'widget.lpt-fit',
  title: 'Fit Track',
  border: false,
  scrollable: true,
  bodyStyle: 'background:transparent',

  initComponent: function () {
    var me = this;

    var activityStore = Ext.create('Ext.data.Store', {
      fields: ['id', 'performedOn', 'activityName', 'durationMinutes', 'distanceKm', 'calories', 'perceivedEffort', 'notes'],
      pageSize: 10,
      autoLoad: true,
      proxy: {
        type: 'ajax',
        url: '/api/v1/fit/activity-logs',
        headers: { 'X-Client-ID': Api.getClientID() },
        reader: { type: 'json', rootProperty: 'data', totalProperty: 'total' },
        listeners: {
          exception: function (proxy, response) {
            var message = 'Could not load activity logs.';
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
    var measurementStore = Ext.create('Ext.data.Store', {
      fields: ['id', 'measuredOn', 'kind', 'weightKg', 'heightCm', 'waistCm', 'neckCm', 'restingHeartRateBpm', 'notes', 'bmi'],
      pageSize: 10,
      autoLoad: true,
      proxy: {
        type: 'ajax',
        url: '/api/v1/fit/measurements?paginate=true',
        headers: { 'X-Client-ID': Api.getClientID() },
        reader: { type: 'json', rootProperty: 'data', totalProperty: 'total' },
        listeners: {
          exception: function (proxy, response) {
            var message = 'Could not load progress history.';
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
    var activityFilterStore = Api.store('/fit/activities', ['id', 'name']);

    me.items = [{
      xtype: 'container',
      width: '100%',
      layout: 'vbox',
      margin: '10 0 0 0',
      padding: '4 0 14 15',
      items: [
        { xtype: 'component', html: '<div class="lpt-subtitle">Track your measurements and activities over time.</div>' },
        {
          xtype: 'toolbar',
          width: '100%',
          margin: '10 0 0',
          items: [
            { text: 'Add progress', handler: function () { me.addMeasurement(); } },
            { text: 'Add activity', handler: function () { me.addActivity(); } },
            { text: 'Activity master', handler: function () { me.openActivityMaster(); } }
          ]
        }
      ]
    }, {
      xtype: 'container',
      itemId: 'fitStats',
      layout: { type: 'column' },
      defaults: { xtype: 'panel', cls: 'lpt-card lpt-stat', columnWidth: 0.25, height: 125, margin: '0 10 12 0', bodyPadding: 10 },
      items: [
        { itemId: 'weight', html: me.statHTML('Weight', '—', '') },
        { itemId: 'waist', html: me.statHTML('Waist', '—', '') },
        { itemId: 'bmi', html: me.statHTML('BMI', '—', '') },
        { itemId: 'activity', html: me.statHTML('This week', '0 min', 'Activity') }
      ]
    }, {
      xtype: 'panel',
      cls: 'lpt-card',
      title: 'Progress chart',
      margin: '0 10 12 0',
      bodyPadding: 12,
      layout: 'fit',
      height: 350,
      tbar: [
        { xtype: 'tbtext', text: 'Measure' },
        {
          xtype: 'combobox', itemId: 'metric', width: 120, editable: false, value: 'weightKg',
          store: [['weightKg', 'Weight'], ['bmi', 'BMI']],
          listeners: { change: function () { me.loadChart(); } }
        },
        { xtype: 'tbfill' },
        {
          xtype: 'combobox', itemId: 'period', width: 120, editable: false, value: 'month',
          store: [['week', '1 week'], ['month', '1 month'], ['year', '1 year'], ['all', 'All time']],
          listeners: { change: function () { me.loadChart(); } }
        }
      ],
      items: [{
        xtype: 'cartesian',
        itemId: 'progressChart',
        insetPadding: 40,
        store: { fields: ['date', 'weightKg', 'bmi'], data: [] },
        axes: [
          { type: 'numeric', position: 'left', fields: ['weightKg'], grid: true, minimum: 0 },
          { type: 'category', position: 'bottom', fields: ['date'], label: { rotate: { degrees: -35 } } }
        ],
        series: [{
          type: 'line', xField: 'date', yField: 'weightKg',
          marker: { radius: 4, lineWidth: 2 },
          style: { stroke: '#4d8bad', lineWidth: 3 },
          highlight: { size: 7, radius: 7 }
        }]
      }]
    }, {
      xtype: 'panel',
      cls: 'lpt-card',
      title: 'Progress history',
      margin: '0 10 12 0',
      items: [{
        xtype: 'grid',
        itemId: 'measurementGrid',
        minHeight: 280,
        store: measurementStore,
        tbar: [
          { xtype: 'datefield', emptyText: 'From', itemId: 'measurementFrom', format: 'Y-m-d', submitFormat: 'Y-m-d', listeners: { change: function () { me.filterMeasurements(); }, scope: me } },
          { xtype: 'datefield', emptyText: 'To', itemId: 'measurementTo', format: 'Y-m-d', submitFormat: 'Y-m-d', listeners: { change: function () { me.filterMeasurements(); }, scope: me } },
          { text: 'Clear Filters', handler: function () {
            me.down('#measurementFrom').reset();
            me.down('#measurementTo').reset();
            me.filterMeasurements();
          } }
        ],
        columns: [
          { text: 'Date', dataIndex: 'measuredOn', width: 110 },
          { text: 'Type', dataIndex: 'kind', flex:1, renderer: function (value) { return value === 'initial' ? 'Initial setup' : 'Progress'; } },
          { text: 'Weight', dataIndex: 'weightKg', renderer: function (value) { return value + ' kg'; } },
          { text: 'Height', dataIndex: 'heightCm', renderer: function (value) { return value + ' cm'; } },
          { text: 'BMI', dataIndex: 'bmi', renderer: function (value) { return Number(value).toFixed(1); } },
          { text: 'Waist', dataIndex: 'waistCm', renderer: function (value) { return value ? value + ' cm' : '—'; } },
          { text: 'Neck', dataIndex: 'neckCm', renderer: function (value) { return value ? value + ' cm' : '—'; } },
          { text: 'Resting HR', dataIndex: 'restingHeartRateBpm', renderer: function (value) { return value || '—'; } },
          { text: 'Notes', dataIndex: 'notes', flex:1, renderer: function (value) { return value || '—'; } },
          {
            xtype: 'actioncolumn',
            text: 'Actions',
            width: 104,
            tdCls: 'lpt-maintenance-actions',
            items: [{
              iconCls: 'x-fa fa-edit',
              tooltip: 'Edit measurement',
              handler: function (actionGrid, rowIndex) {
                me.editMeasurement(actionGrid.getStore().getAt(rowIndex));
              }
            }, {
              iconCls: 'x-fa fa-trash',
              tooltip: 'Delete measurement',
              handler: function (actionGrid, rowIndex) {
                me.deleteMeasurement(actionGrid.getStore().getAt(rowIndex));
              }
            }]
          }
        ],
        dockedItems: [{
          xtype: 'pagingtoolbar',
          store: measurementStore,
          dock: 'bottom',
          displayInfo: true
        }]
      }]
    }, {
      xtype: 'panel',
      cls: 'lpt-card',
      title: 'Activity log',
      margin: '0 10 12 0',
      items: [{
        xtype: 'grid',
        itemId: 'activityGrid',
        minHeight: 280,
        store: activityStore,
        tbar: [
          {
            xtype: 'combobox', itemId: 'activityFilter', editable: false,
            store: activityFilterStore, displayField: 'name', valueField: 'id',
            listeners: { change: function () { me.filterActivityLogs(); }, scope: me },
            queryMode: 'local', emptyText: 'All activities'
          },
          { xtype: 'datefield', emptyText: 'From', itemId: 'activityFrom', format: 'Y-m-d', submitFormat: 'Y-m-d', listeners: { change: function () { me.filterActivityLogs(); }, scope: me } },
          { xtype: 'datefield', emptyText: 'To', itemId: 'activityTo', format: 'Y-m-d', submitFormat: 'Y-m-d', listeners: { change: function () { me.filterActivityLogs(); }, scope: me } },
          { text: 'Clear Filters', handler: function () {
            me.down('#activityFilter').clearValue();
            me.down('#activityFrom').reset();
            me.down('#activityTo').reset();
            me.filterActivityLogs();
          } }
        ],
        columns: [
          { text: 'Date', dataIndex: 'performedOn', width: 110 },
          { text: 'Activity', dataIndex: 'activityName', flex: 1 },
          { text: 'Duration', dataIndex: 'durationMinutes', width: 100, renderer: function (value) { return value + ' min'; } },
          { text: 'Distance', dataIndex: 'distanceKm', width: 100, renderer: function (value) { return value ? value + ' km' : '—'; } },
          { text: 'Calories', dataIndex: 'calories', width: 100, renderer: function (value) { return value || '—'; } },
          { text: 'Effort', dataIndex: 'perceivedEffort', width: 90, renderer: function (value) { return value ? value + ' / 5' : '—'; } },
          { text: 'Notes', dataIndex: 'notes', flex: 1, renderer: function (value) { return value || '—'; } },
          {
            xtype: 'actioncolumn',
            text: 'Actions',
            width: 104,
            tdCls: 'lpt-maintenance-actions',
            items: [{
              iconCls: 'x-fa fa-edit',
              tooltip: 'Edit activity log',
              handler: function (actionGrid, rowIndex) {
                me.editActivityLog(actionGrid.getStore().getAt(rowIndex));
              }
            }, {
              iconCls: 'x-fa fa-trash',
              tooltip: 'Delete activity log',
              handler: function (actionGrid, rowIndex) {
                var record = actionGrid.getStore().getAt(rowIndex);
                Ext.Msg.confirm('Delete activity log?', 'Delete the "' + Ext.String.htmlEncode(record.get('activityName')) + '" activity log?', function (answer) {
                  if (answer !== 'yes') { return; }
                  Api.request({
                    url: '/fit/activity-logs/' + encodeURIComponent(record.get('id')),
                    method: 'DELETE',
                    success: function () {
                      me.refreshData();
                      Api.toast('Activity log deleted.');
                    },
                    failure: function (message) {
                      Ext.Msg.alert('Delete failed', Ext.String.htmlEncode(message));
                    }
                  });
                });
              }
            }]
          }
        ],
        dockedItems: [{
          xtype: 'pagingtoolbar',
          store: activityStore,
          dock: 'bottom',
          displayInfo: true
        }]
      }]
    }];
    me.callParent();
  },

  statHTML: function (label, value, meta, warning) {
    return '<div class="lpt-stat-label">' + Ext.String.htmlEncode(label) + '</div>' +
      '<div class="lpt-stat-value ' + (warning ? 'lpt-warning' : '') + '">' + Ext.String.htmlEncode(value) + '</div>' +
      '<div class="lpt-stat-meta">' + Ext.String.htmlEncode(meta || '') + '</div>';
  },

  refreshData: function () {
    var me = this;
    Api.request({
      url: '/fit/dashboard',
      success: function (data) {
        var current = data.current;
        me.down('#weight').update(me.statHTML('Current weight', current ? current.weightKg.toFixed(1) + ' kg' : '—', current ? current.measuredOn : 'Initial setup needed'));
        me.down('#waist').update(me.statHTML('Waist', current && current.waistCm ? current.waistCm + ' cm' : '—', current ? current.measuredOn : ''));
        var range = data.idealBmi;
        var bmiLabel = current ? current.bmi.toFixed(1) : '—';
        var bmiMeta = range ? 'Age ' + range.age + ' • ideal ' + range.minimum + '–' + range.maximum : 'Add your date of birth for age-based guidance';
        me.down('#bmi').update(me.statHTML('BMI', bmiLabel, bmiMeta, Boolean(data.bmiOutsideIdealRange)));
        me.down('#activity').update(me.statHTML('This week', data.weeklyActivityMinutes + ' min', data.weeklyActivityCount + ' activities'));
      }
    });
    me.down('#activityGrid').getStore().load();
    me.down('#measurementGrid').getStore().load();
    me.loadChart();
  },

  filterActivityLogs: function () {
    var me = this;
    var fromField = me.down('#activityFrom');
    var toField = me.down('#activityTo');
    var from = fromField.getValue();
    var to = toField.getValue();
    if (from && to && from > to) {
      Ext.Msg.alert('Invalid date range', 'The start date must not be after the end date.');
      return;
    }
    var proxy = me.down('#activityGrid').getStore().getProxy();
    proxy.setExtraParam('activityId', me.down('#activityFilter').getValue() || '');
    proxy.setExtraParam('from', from ? fromField.getSubmitValue() : '');
    proxy.setExtraParam('to', to ? toField.getSubmitValue() : '');
    me.down('#activityGrid').getStore().loadPage(1);
  },

  filterMeasurements: function () {
    var me = this;
    if (!me.rendered) { return; }
    var fromField = me.down('#measurementFrom');
    var toField = me.down('#measurementTo');
    var from = fromField.getValue();
    var to = toField.getValue();
    if (from && to && from > to) {
      Ext.Msg.alert('Invalid date range', 'The start date must not be after the end date.');
      return;
    }
    var params = new URLSearchParams({ paginate: 'true' });
    if (from) { params.set('from', fromField.getSubmitValue()); }
    if (to) { params.set('to', toField.getSubmitValue()); }
    var store = me.down('#measurementGrid').getStore();
    store.getProxy().setUrl('/api/v1/fit/measurements?' + params.toString());
    store.loadPage(1);
  },

  loadChart: function () {
    var me = this;
    if (!me.rendered) { return; }
    var metric = me.down('#metric').getValue();
    var period = me.down('#period').getValue();
    var chart = me.down('#progressChart');
    Api.request({
      url: '/fit/chart?period=' + encodeURIComponent(period),
      success: function (data) {
        chart.getStore().loadData(data);
        chart.getAxes()[0].setFields([metric]);
        chart.getSeries()[0].setYField(metric);
        chart.getSeries()[0].setTitle(metric === 'bmi' ? 'BMI' : 'Weight (kg)');
      }
    });
  },

  addMeasurement: function () {
    var me = this;
    Api.request({
      url: '/fit/dashboard',
      success: function (dashboard) { me.openMeasurementWindow(dashboard.initialized ? 'progress' : 'initial'); }
    });
  },

  editMeasurement: function (record) {
    this.openMeasurementWindow(record.get('kind'), record);
  },

  deleteMeasurement: function (record) {
    var me = this;
    Ext.Msg.confirm('Delete measurement?', 'Delete the measurement recorded on ' + Ext.String.htmlEncode(record.get('measuredOn')) + '?', function (answer) {
      if (answer !== 'yes') { return; }
      Api.request({
        url: '/fit/measurements/' + encodeURIComponent(record.get('id')),
        method: 'DELETE',
        success: function () {
          me.refreshData();
          Api.toast('Measurement deleted.');
        },
        failure: function (message) {
          Ext.Msg.alert('Delete failed', Ext.String.htmlEncode(message));
        }
      });
    });
  },

  openMeasurementWindow: function (kind, record) {
    var me = this;
    var form = Ext.create('Ext.form.Panel', {
      bodyPadding: 16,
      scrollable: true,
      defaults: { anchor: '100%', allowBlank: true },
      items: [
        { xtype: 'datefield', name: 'measuredOn', fieldLabel: 'Date', format: 'Y-m-d', submitFormat: 'Y-m-d', allowBlank: false, value: record ? record.get('measuredOn') : new Date() },
        { xtype: 'numberfield', name: 'weightKg', fieldLabel: 'Weight (kg)', minValue: 1, allowBlank: false, value: record && record.get('weightKg') },
        { xtype: 'numberfield', name: 'heightCm', fieldLabel: 'Height (cm)', minValue: 1, allowBlank: false, value: record && record.get('heightCm') },
        { xtype: 'numberfield', name: 'waistCm', fieldLabel: 'Waist (cm)', minValue: 0, value: record && record.get('waistCm') },
        { xtype: 'numberfield', name: 'neckCm', fieldLabel: 'Neck (cm)', minValue: 0, value: record && record.get('neckCm') },
        { xtype: 'numberfield', name: 'restingHeartRateBpm', fieldLabel: 'Resting heart rate (bpm)', minValue: 1, allowDecimals: false, value: record && record.get('restingHeartRateBpm') },
        { xtype: 'textareafield', name: 'notes', fieldLabel: 'Notes', value: record && record.get('notes') }
      ],
      buttons: [{
        text: 'Save',
        handler: function (button) {
          if (!form.getForm().isValid()) { return; }
          var data = Ext.apply(form.getForm().getValues(), { kind: kind });
          Ext.Array.each(['waistCm', 'neckCm', 'restingHeartRateBpm'], function (key) {
            if (data[key] === '') { delete data[key]; } else if (data[key] !== undefined) { data[key] = Number(data[key]); }
          });
          data.weightKg = Number(data.weightKg);
          data.heightCm = Number(data.heightCm);
          data.kind = kind;
          Api.saveJSON('/fit/measurements' + (record ? '/' + encodeURIComponent(record.get('id')) : ''), data, function () {
            button.up('window').close();
            me.refreshData();
          }, record ? 'PUT' : 'POST');
        }
      }, { text: 'Cancel', handler: function (button) { button.up('window').close(); } }]
    });
    Ext.create('Ext.window.Window', {
      title: record ? 'Edit progress' : (kind === 'initial' ? 'Initial Fit Track setup' : 'Add progress'),
      modal: true,
      width: Math.min(520, Ext.Element.getViewportWidth() - 32),
      maxHeight: Ext.Element.getViewportHeight() - 32,
      layout: 'fit',
      items: [form]
    }).show();
  },

  openActivityMaster: function () {
    var store = Ext.create('Ext.data.Store', {
      fields: ['id', 'name'],
      pageSize: 10,
      autoLoad: true,
      proxy: {
        type: 'ajax',
        url: '/api/v1/fit/activities',
        headers: { 'X-Client-ID': Api.getClientID() },
        reader: { type: 'json', rootProperty: 'data', totalProperty: 'total' },
        listeners: {
          exception: function (proxy, response) {
            var message = 'Could not load activity master.';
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
    var grid = Ext.create('Ext.grid.Panel', {
      store: store,
      border: false,
      tbar: [{
        text: 'Add',
        handler: function () {
          var record = Ext.create(store.getModel(), { name: '' });
          store.insert(0, record);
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
              store.getProxy().setExtraParam('name', Ext.String.trim(field.getValue() || ''));
              store.loadPage(1);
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
              url: '/fit/activities' + (isNew ? '' : '/' + encodeURIComponent(record.get('id'))),
              method: isNew ? 'POST' : 'PUT',
              data: { name: Ext.String.trim(record.get('name')) },
              success: function (response) {
                if (isNew) { record.set('id', response.id); }
                record.commit();
                grid.setDisabled(false);
                store.load();
              },
              failure: function (message) {
                if (isNew) {
                  store.remove(record);
                } else {
                  record.reject();
                }
                grid.setDisabled(false);
                Ext.Msg.alert('Save failed', Ext.String.htmlEncode(message));
              }
            });
          },
          canceledit: function (editor, context) {
            if (context.record.phantom) { store.remove(context.record); }
          }
        }
      }],
      columns: [
        { text: 'Activity name', dataIndex: 'name', flex: 1, editor: { xtype: 'textfield', allowBlank: false } },
        {
          xtype: 'actioncolumn',
          text: 'Action',
          width: 70,
          items: [{
            iconCls: 'x-fa fa-trash',
            tooltip: 'Delete',
            handler: function (actionGrid, rowIndex) {
              var record = actionGrid.getStore().getAt(rowIndex);
              Ext.Msg.confirm('Delete activity?', 'Delete "' + Ext.String.htmlEncode(record.get('name')) + '"?', function (answer) {
                if (answer !== 'yes') { return; }
                Api.request({
                  url: '/fit/activities/' + encodeURIComponent(record.get('id')),
                  method: 'DELETE',
                  success: function () { store.load(); },
                  failure: function (message) {
                    Ext.Msg.alert('Delete failed', Ext.String.htmlEncode(message));
                  }
                });
              });
            }
          }]
        }
      ],
      dockedItems: [{
        xtype: 'pagingtoolbar',
        store: store,
        dock: 'bottom',
        displayInfo: true
      }]
    });
    Ext.create('Ext.window.Window', {
      title: 'Activity master',
      modal: true,
      width: '50%',
      height: 420,
      layout: 'fit',
      items: [grid]
    }).show();
  },

  addActivity: function () {
    var me = this;
    var activityStore = Api.store('/fit/activities', ['id', 'name']);
    var form = Ext.create('Ext.form.Panel', {
      bodyPadding: 16,
      scrollable: true,
      defaults: { anchor: '100%' },
      items: [
        {
          xtype: 'combobox', name: 'activityId', fieldLabel: 'Activity', store: activityStore,
          displayField: 'name', valueField: 'id', queryMode: 'local', editable: true,
          forceSelection: false, emptyText: 'Choose or type a new activity'
        },
        { xtype: 'datefield', name: 'performedOn', fieldLabel: 'Date', format: 'Y-m-d', submitFormat: 'Y-m-d', value: new Date(), allowBlank: false },
        { xtype: 'numberfield', name: 'durationMinutes', fieldLabel: 'Duration (minutes)', minValue: 1, allowDecimals: false, allowBlank: false },
        { xtype: 'numberfield', name: 'distanceKm', fieldLabel: 'Distance (km)', minValue: 0 },
        { xtype: 'numberfield', name: 'calories', fieldLabel: 'Calories', minValue: 0, allowDecimals: false },
        { xtype: 'numberfield', name: 'perceivedEffort', fieldLabel: 'Perceived effort (1–5)', minValue: 1, maxValue: 5, allowDecimals: false },
        { xtype: 'textareafield', name: 'notes', fieldLabel: 'Notes' }
      ],
      buttons: [{
        text: 'Save activity',
        handler: function (button) {
          if (!form.getForm().isValid()) { return; }
          var data = form.getForm().getValues();
          var combo = form.down('combobox');
          var selected = combo.getSelection();
          if (selected) {
            data.activityId = selected.get('id');
          } else {
            data.activityName = Ext.String.trim(combo.getRawValue());
            delete data.activityId;
          }
          ['durationMinutes', 'distanceKm', 'calories', 'perceivedEffort'].forEach(function (key) {
            if (data[key] === '') { delete data[key]; } else { data[key] = Number(data[key]); }
          });
          Api.saveJSON('/fit/activity-logs', data, function () {
            button.up('window').close();
            me.down('#activityGrid').getStore().load();
            me.refreshData();
          });
        }
      }, { text: 'Cancel', handler: function (button) { button.up('window').close(); } }]
    });
    Ext.create('Ext.window.Window', {
      title: 'Add activity',
      modal: true,
      width: Math.min(560, Ext.Element.getViewportWidth() - 32),
      maxHeight: Ext.Element.getViewportHeight() - 32,
      layout: 'fit',
      items: [form]
    }).show();
  },

  editActivityLog: function (record) {
    var me = this;
    var activityStore = Api.store('/fit/activities', ['id', 'name']);
    var form = Ext.create('Ext.form.Panel', {
      bodyPadding: 16,
      scrollable: true,
      defaults: { anchor: '100%' },
      items: [
        {
          xtype: 'combobox', name: 'activityId', fieldLabel: 'Activity', store: activityStore,
          displayField: 'name', valueField: 'id', queryMode: 'local', editable: true,
          forceSelection: false, allowBlank: false, emptyText: 'Choose or type a new activity'
        },
        { xtype: 'datefield', name: 'performedOn', fieldLabel: 'Date', format: 'Y-m-d', submitFormat: 'Y-m-d', allowBlank: false },
        { xtype: 'numberfield', name: 'durationMinutes', fieldLabel: 'Duration (minutes)', minValue: 1, allowDecimals: false, allowBlank: false },
        { xtype: 'numberfield', name: 'distanceKm', fieldLabel: 'Distance (km)', minValue: 0 },
        { xtype: 'numberfield', name: 'calories', fieldLabel: 'Calories', minValue: 0, allowDecimals: false },
        { xtype: 'numberfield', name: 'perceivedEffort', fieldLabel: 'Perceived effort (1–5)', minValue: 1, maxValue: 5, allowDecimals: false },
        { xtype: 'textareafield', name: 'notes', fieldLabel: 'Notes' }
      ],
      buttons: [{
        text: 'Save changes',
        handler: function (button) {
          if (!form.getForm().isValid()) { return; }
          var data = form.getForm().getValues();
          var combo = form.down('combobox');
          var selected = combo.getSelection();
          if (selected) {
            data.activityId = selected.get('id');
          } else {
            data.activityName = Ext.String.trim(combo.getRawValue());
            if (!data.activityName) {
              Ext.Msg.alert('Validation failed', 'Activity is required.');
              return;
            }
            delete data.activityId;
          }
          ['durationMinutes', 'distanceKm', 'calories', 'perceivedEffort'].forEach(function (key) {
            if (data[key] === '') { delete data[key]; } else { data[key] = Number(data[key]); }
          });
          Api.saveJSON('/fit/activity-logs/' + encodeURIComponent(record.get('id')), data, function () {
            button.up('window').close();
            me.refreshData();
          }, 'PUT');
        }
      }, { text: 'Cancel', handler: function (button) { button.up('window').close(); } }]
    });
    form.getForm().setValues({
      activityId: record.get('activityId'),
      performedOn: record.get('performedOn'),
      durationMinutes: record.get('durationMinutes'),
      distanceKm: record.get('distanceKm'),
      calories: record.get('calories'),
      perceivedEffort: record.get('perceivedEffort'),
      notes: record.get('notes')
    });
    Ext.create('Ext.window.Window', {
      title: 'Edit activity log',
      modal: true,
      width: Math.min(560, Ext.Element.getViewportWidth() - 32),
      maxHeight: Ext.Element.getViewportHeight() - 32,
      layout: 'fit',
      items: [form]
    }).show();
  }
});
