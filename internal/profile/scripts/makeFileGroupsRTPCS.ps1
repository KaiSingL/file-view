# Debug log: Starting the script
Write-Host "Starting script to create file_groups.yaml in each subfolder"

# Get all subdirectories in the current directory
$subdirs = Get-ChildItem -Directory
Write-Host "Found $($subdirs.Count) subdirectories in the parent directory."

# Define an ordered hashtable with matching patterns as keys and headers as values
$patterns = [ordered]@{
    '*_agenda_*.docx' = 'Agenda'
    'minutes_of_*' = 'Minutes'
    '*_merged*'= 'Deployment Status'
    '*msl*.docx' = 'Service Level Reports'
    '*mhc*' = 'System Performance Statistics'
    '*_maintenance_pro*.xlsx' = 'Maintenance Progress Report'
    '*_Tasks_*.*.xlsx' = 'Task List'
    'Quarterly*.docx' = 'Quarterly Report'
    'RTPCS_EOL_*.xlsx' = 'End of Life of Software and Hardware'
    '*_Connection_*.xlsx' = 'Summary of Connection Incidents'
}

# Loop through each subdirectory
foreach ($subdir in $subdirs) {
    Write-Host "Processing subdirectory: $($subdir.Name)"

    # Get all files in the subdirectory, excluding the yaml file itself if it exists
    $files = Get-ChildItem -Path $subdir.FullName -File | Where-Object { $_.Name -ne 'file_groups.yaml' }
    Write-Host "Found $($files.Count) files in $($subdir.Name)."

    # Initialize output string for yaml
    $output = "file_groups:`n"

    # Initialize group number
    $groupNum = 1

    # Loop through each pattern in order
    foreach ($pattern in $patterns.Keys) {
        Write-Host "Processing pattern: $pattern in $($subdir.Name)"

        # Find matching files and sort them by name for consistency
        $matchedFiles = $files | Where-Object { $_.Name -like $pattern } | Sort-Object Name
        Write-Host "Matched $($matchedFiles.Count) files for pattern '$pattern' in $($subdir.Name)."

        # If matches found, add to output
        if ($matchedFiles.Count -gt 0) {
            $header = $patterns[$pattern]
            $output += "  '$groupNum':`n    header: $header`n    files:`n"

            foreach ($file in $matchedFiles) {
                $output += "    - $($file.Name)`n"
            }

            $groupNum++
        }
    }

    # Write the output to file_groups.yaml in the subdirectory, overwriting if it exists
    $yamlPath = Join-Path -Path $subdir.FullName -ChildPath 'file_groups.yaml'
    $output | Out-File -FilePath $yamlPath -Encoding utf8 -Force
    Write-Host "Created file_groups.yaml in $($subdir.Name) successfully."
}

Write-Host "Script completed."
