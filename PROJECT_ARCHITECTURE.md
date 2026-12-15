Listing Folder:
1. android: resource for mobile application use flutter
2. web: resource for web application 
    2a. api: use Go + Gin
    2b. client: use Extjs (sencha)
    2c. database: store data use SQLite for web application (init and testing)

In this laptop ready for development
flutter: installed
android-sdk: installed
sencha cmd: installed
sencha sdk location: /home/me/LexarStorage/Projects/Extjs/sdk/ext-7.0.0

# Project Name: Live Personal Tool
# Main Module: 
- **Fit Track**
- **Vehicle Maintenance**
- **Credit Loan Monitor**
# Features:
- Sync data using google drive
- Profile Settings (Photo, Name, Date of Birth, Address, Email)
- Backup to local (just available in web)
- Restore data (just available in web)

## Fit Track
1. Setup init input date, Weight (kg) and Height (cm), optional fill: Waist (cm), Neck (cm) and Resting Heart Rate (bpm)
2. Input Progress: Date, Weight (kg) and Height (cm), optional fill: Waist (cm), Neck (cm), Resting Heart Rate (bpm) and Notes.
3. Input Activity: Date, Activity (Walk, Stationary bike, Weight training, Swimming, etc. can add from this input form activity or Master Data Screen), Duration (minutes), Distances (km) - optional, Calories - optional, Perceived effort (1-5), Notes.
4. Master Data Activity: Name.
5. Dashboard: Card info for Current Weight, Waist, BMI (from init or latest input progress) and Total Activity (this week). Target Ideal BMI base on age. If not ideal, warning color. Chart curve progress for Weight or BMI with period (can see the progress like month to month or year to year).

## Vehicle Maintenance
1. Input Master Vehicle: Name, Vehicle License Plate, Vehicle Type (Motorcycle, Car), Location - optional
2. Input Maintenance: Choose Vehicle, Category (Routine, Engine, Electrical, Undercarriage, Body, etc. can add from this input form maintenance or Master Data Screen), Maintenance Name, Detail Maintenance (Date, Odometer (km) - optional, Target Date, Target Odometer (km)), Cost (List Sparepart Cost (Name, qty, price) and List Service Fees (Name, price)), Notes, List Documentation (Upload Images)
3. Master Data Category: Name, Period (month), Odometer (km). Field Period impacted for field Target Date in input Maintenance field Date, example Routine - 6 month - 5.000 km -> Input Maintenance fill Date: 01-01-2026 -> then field Target Date fill with plus 6 month: 01-07-2026. But user can still change the Target Date, if not define the Period just make Target Date with blank. Field Odometer impacted for field Target Odometer after fill Odometer, like example before, if User input Odometer 12.000 -> field Target Odometer fill with 17.000. Same rule with date, user can change the Target Odometer, if not define make it blank.
4. Dashboard: Card info for Total Vehicle and Total Expenditure (cost + service fee) with period (choose this Month or this Year) and Vehicle (All or choose some vehicle). List Maintenance (last 10 record by date desc), Information must be show: Date, Vehicle Name, Category, Maintenance Name, Cost (include service fee), have filter for search (maintenance name), categories (choose some category), vehicle (all or choose some vehicle) and filter date (this year or custom start date and end date).

## Credit Loan Monitor
1. Source master CRUD: Name, Address, Active status, and actions in a table with ExtJS RowEditor. Sources referenced by credit loans cannot be deleted and can instead be deactivated; unused sources are soft-deleted as sync tombstones.
2. Input Credit Loan: Choose Source Loan, Program Name, Marketer, Loan, Period (months), Type (Flat / Float), Monthly Rate (%) -> Show Listing Table Simulation: Number, Installment Amount, Principal Installment, Remaining Loan Principal -> Save. Flat interest is charged monthly on the original principal; float interest is charged monthly on the reducing balance.
3. Credit Loan: List Credit Loan (Name, Marketer, Source, Type, Monthly Rate, Amount, Installment, Done, Remaining installments, Overdue, Available balance) -> choose the credit loan -> choose an installment and record a payment. Any overpayment adds to that loan's available balance; using the balance for a later installment is optional, and the transfer amount is the remaining installment amount after balance usage. Payment dates can be edited with the payment history row editor. Users can soft-delete individual payments or a loan with its payment history.
4. Dashboard: Total Credit Loan and Listing last payment credit loan.