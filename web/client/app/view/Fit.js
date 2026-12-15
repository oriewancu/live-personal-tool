Ext.define('LivePersonalTool.view.Fit', {
  extend: 'Ext.panel.Panel',
  alias: 'widget.lpt-fit',
  title: 'Fit Track',
  border: false,
  scrollable: true,
  bodyStyle: 'background:transparent',

  initComponent: function () {
    var me = this;
    me.items = [{
      xtype: 'container',
      width: '100%',
      layout: 'vbox',
      margin: '10 0 0 0',
      padding: '4 0 14 15',
      items: [
        { xtype: 'component', html: '<div class="lpt-page-title">Fit Track</div><div class="lpt-subtitle">Track your measurements and activities over time.</div>' },
        {
          xtype: 'toolbar',
          width: '100%',
          margin: '10 0 0',
          items: [
            { text: 'Add progress', handler: function () { me.addMeasurement(); } },
            { text: 'Add activity', handler: function () { me.addActivity(); } },
            { text: 'Activity master', handler: function () { me.addActivityMaster(); } }
          ]
        }
      ]
    }, {
      xtype: 'container',
      itemId: 'fitStats',
      layout: { type: 'column' },
      defaults: { xtype: 'panel', cls: 'lpt-card lpt-stat', columnWidth: 0.5, height: 125, margin: '0 10 12 0', bodyPadding: 10 },
      items: [
        { itemId: 'weight', html: me.statHTML('Weight', '—', '') },
        { itemId: 'waist', html: me.statHTML('Waist', '—', '') },
        { itemId: 'bmi', html: me.statHTML('BMI', '—', '') },
        { itemId: 'activity', html: me.statHTML('This week', '0 min', 'Activity') }
      ]
    }, {
      xtype: 'panel',
      cls: 'lpt-card',
      title: 'Progress history',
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
        insetPadding: 20,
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
      title: 'Activity log',
      margin: '0 10 12 0',
      items: [{
        xtype: 'grid',
        itemId: 'activityGrid',
        minHeight: 280,
        store: Api.store('/fit/activity-logs', ['id', 'performedOn', 'activityName', 'durationMinutes', 'distanceKm', 'calories', 'perceivedEffort', 'notes']),
        columns: [
          { text: 'Date', dataIndex: 'performedOn', width: 110 },
          { text: 'Activity', dataIndex: 'activityName', flex: 1 },
          { text: 'Duration', dataIndex: 'durationMinutes', width: 100, renderer: function (value) { return value + ' min'; } },
          { text: 'Distance', dataIndex: 'distanceKm', width: 100, renderer: function (value) { return value ? value + ' km' : '—'; } },
          { text: 'Calories', dataIndex: 'calories', width: 100, renderer: function (value) { return value || '—'; } },
          { text: 'Effort', dataIndex: 'perceivedEffort', width: 90, renderer: function (value) { return value ? value + ' / 5' : '—'; } }
        ]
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
    me.loadChart();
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

  openMeasurementWindow: function (kind) {
    var me = this;
    var form = Ext.create('Ext.form.Panel', {
      bodyPadding: 16,
      scrollable: true,
      defaults: { anchor: '100%', allowBlank: true },
      items: [
        { xtype: 'datefield', name: 'measuredOn', fieldLabel: 'Date', format: 'Y-m-d', submitFormat: 'Y-m-d', allowBlank: false, value: new Date() },
        { xtype: 'numberfield', name: 'weightKg', fieldLabel: 'Weight (kg)', minValue: 1, allowBlank: false },
        { xtype: 'numberfield', name: 'heightCm', fieldLabel: 'Height (cm)', minValue: 1, allowBlank: false },
        { xtype: 'numberfield', name: 'waistCm', fieldLabel: 'Waist (cm)', minValue: 0 },
        { xtype: 'numberfield', name: 'neckCm', fieldLabel: 'Neck (cm)', minValue: 0 },
        { xtype: 'numberfield', name: 'restingHeartRateBpm', fieldLabel: 'Resting heart rate (bpm)', minValue: 1, allowDecimals: false },
        { xtype: 'textareafield', name: 'notes', fieldLabel: 'Notes' }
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
          Api.saveJSON('/fit/measurements', data, function () {
            button.up('window').close();
            me.refreshData();
          });
        }
      }, { text: 'Cancel', handler: function (button) { button.up('window').close(); } }]
    });
    Ext.create('Ext.window.Window', {
      title: kind === 'initial' ? 'Initial Fit Track setup' : 'Add progress',
      modal: true,
      width: Math.min(520, Ext.Element.getViewportWidth() - 32),
      maxHeight: Ext.Element.getViewportHeight() - 32,
      layout: 'fit',
      items: [form]
    }).show();
  },

  addActivityMaster: function () {
    Api.request({
      url: '/fit/activities',
      success: function () {
        Ext.Msg.prompt('Activity master', 'Activity name', function (button, value) {
          if (button === 'ok' && Ext.String.trim(value)) {
            Api.saveJSON('/fit/activities', { name: Ext.String.trim(value) });
          }
        });
      }
    });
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
  }
});
